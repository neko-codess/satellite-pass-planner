"""Generate golden reference data with skyfield.

skyfield is an independent, well-tested astronomy library. We feed it the
SAME TLE snapshot and stations the Go code uses, and save its answers as
JSON. The Go golden tests then compare their own results against these.

Run:  make golden   (uses tools/reference/.venv)
"""

import json
import pathlib
from datetime import datetime, timedelta, timezone

from skyfield.api import EarthSatellite, load, wgs84

ROOT = pathlib.Path(__file__).resolve().parents[2]
OUT = ROOT / "testdata" / "golden"

# A fixed window, NOT "now", so the golden data never changes on its own.
# It starts just after the snapshot's TLE epochs, where SGP4 is most accurate.
START = datetime(2026, 12, 11, 0, 0, tzinfo=timezone.utc)
HOURS = 48
MIN_ELEVATION = 10.0
SUBPOINT_STEP_MIN = 10


def read_tles(path):
    lines = [l.rstrip() for l in path.read_text().splitlines() if l.strip()]
    return [(lines[i].strip(), lines[i + 1], lines[i + 2]) for i in range(0, len(lines), 3)]


def iso(t):
    return t.utc_datetime().strftime("%Y-%m-%dT%H:%M:%S.%fZ")


def main():
    ts = load.timescale()  # built-in leap-second / UT1 data, no download
    t0 = ts.from_datetime(START)
    t1 = ts.from_datetime(START + timedelta(hours=HOURS))

    scenario = json.loads((ROOT / "data" / "demo-scenario.json").read_text())
    stations = scenario["stations"]
    tles = read_tles(ROOT / "data" / "demo-tles.txt")

    subpoints, passes = [], []
    for name, l1, l2 in tles:
        sat = EarthSatellite(l1, l2, name, ts)

        # Sub-satellite points every 10 minutes.
        for k in range(0, HOURS * 60 + 1, SUBPOINT_STEP_MIN):
            t = ts.from_datetime(START + timedelta(minutes=k))
            pos = wgs84.geographic_position_of(sat.at(t))
            subpoints.append({
                "satellite": name,
                "time": iso(t),
                "latDeg": pos.latitude.degrees,
                "lonDeg": pos.longitude.degrees,
                "altKm": pos.elevation.km,
            })

        # Passes: skyfield's find_events returns 0=rise, 1=culminate, 2=set.
        for st in stations:
            topos = wgs84.latlon(st["lat"], st["lon"], elevation_m=st["altM"])
            times, events = sat.find_events(topos, t0, t1, altitude_degrees=MIN_ELEVATION)
            i = 0
            while i < len(events):
                # Keep only complete rise -> culminate -> set triples.
                # Passes clipped by the window edges are skipped.
                if i + 2 < len(events) and list(events[i:i + 3]) == [0, 1, 2]:
                    rise, culm, sett = times[i], times[i + 1], times[i + 2]
                    alt, _, _ = (sat - topos).at(culm).altaz()
                    passes.append({
                        "satellite": name,
                        "stationId": st["id"],
                        "aos": iso(rise),
                        "los": iso(sett),
                        "maxElevationTime": iso(culm),
                        "maxElevationDeg": alt.degrees,
                    })
                    i += 3
                else:
                    i += 1

    OUT.mkdir(parents=True, exist_ok=True)
    meta = {
        "generator": "skyfield",
        "start": START.strftime("%Y-%m-%dT%H:%M:%SZ"),
        "hours": HOURS,
        "minElevationDeg": MIN_ELEVATION,
    }
    (OUT / "subpoints.json").write_text(json.dumps({**meta, "points": subpoints}, indent=1))
    (OUT / "passes.json").write_text(json.dumps({**meta, "passes": passes}, indent=1))
    print(f"wrote {len(subpoints)} sub-points and {len(passes)} passes to {OUT}")


if __name__ == "__main__":
    main()
