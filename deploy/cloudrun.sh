#!/usr/bin/env bash
# Deploy both services to Google Cloud Run.
#
# Prerequisites (once):
#   1. Install gcloud and run: gcloud auth login
#   2. Create a project and SET A BUDGET ALERT (e.g. USD 5) in the console.
#   3. export PROJECT_ID=your-project-id   (optional: REGION, default asia-northeast1 = Tokyo)
#
# Usage:  ./deploy/cloudrun.sh
#
# What it does:
#   - builds linux/amd64 images locally (Apple silicon builds arm64 by default,
#     Cloud Run needs amd64) and pushes them to Artifact Registry,
#   - deploys "orbit" with HTTP/2 end to end (gRPC needs HTTP/2),
#   - deploys "api" publicly, pointing at orbit over TLS on port 443.
set -euo pipefail

: "${PROJECT_ID:?set PROJECT_ID}"
REGION="${REGION:-asia-northeast1}"
REPO="${REPO:-satellite-pass-planner}"
REGISTRY="${REGION}-docker.pkg.dev/${PROJECT_ID}/${REPO}"
TAG="$(git rev-parse --short HEAD)"

gcloud config set project "$PROJECT_ID" >/dev/null
gcloud services enable run.googleapis.com artifactregistry.googleapis.com >/dev/null
gcloud artifacts repositories describe "$REPO" --location "$REGION" >/dev/null 2>&1 ||
  gcloud artifacts repositories create "$REPO" --repository-format docker --location "$REGION"
gcloud auth configure-docker "${REGION}-docker.pkg.dev" --quiet

for svc in orbit api; do
  docker buildx build --platform linux/amd64 -f "services/${svc}/Dockerfile" -t "${REGISTRY}/${svc}:${TAG}" --push .
done

# Orbit: computation on public data only, with input limits and a 10 s
# deadline per request (see docs/DECISIONS.md #17 on authentication).
gcloud run deploy orbit \
  --image "${REGISTRY}/orbit:${TAG}" --region "$REGION" \
  --use-http2 --allow-unauthenticated \
  --cpu 1 --memory 256Mi --concurrency 20 --max-instances 3 --min-instances 0 --timeout 30

ORBIT_HOST="$(gcloud run services describe orbit --region "$REGION" --format 'value(status.url)' | sed 's#https://##')"

gcloud run deploy api \
  --image "${REGISTRY}/api:${TAG}" --region "$REGION" \
  --allow-unauthenticated \
  --set-env-vars "ORBIT_ADDR=${ORBIT_HOST}:443,ORBIT_TLS=true,CELESTRAK_ENABLED=true" \
  --cpu 1 --memory 256Mi --max-instances 1 --min-instances 0 --timeout 60

# max-instances 1 on the API: the demo's in-memory store is per instance, so
# one instance keeps every visitor on the same data.
echo
echo "Live: $(gcloud run services describe api --region "$REGION" --format 'value(status.url)')"
echo "Interview week: gcloud run services update api --region $REGION --min-instances 1   (no cold start)"
