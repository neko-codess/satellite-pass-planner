package usecase

import (
	"math"

	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/domain"
)

// Plain vector maths for imaging access. Everything is in the Earth-fixed
// (ECEF) frame, in km.

func sub(a, b domain.Vec3) domain.Vec3   { return domain.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z} }
func neg(a domain.Vec3) domain.Vec3      { return domain.Vec3{X: -a.X, Y: -a.Y, Z: -a.Z} }
func dot(a, b domain.Vec3) float64       { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func norm(a domain.Vec3) float64         { return math.Sqrt(dot(a, a)) }
func cross(a, b domain.Vec3) domain.Vec3 {
	return domain.Vec3{X: a.Y*b.Z - a.Z*b.Y, Y: a.Z*b.X - a.X*b.Z, Z: a.X*b.Y - a.Y*b.X}
}

// angleBetween returns the angle between two vectors in degrees.
func angleBetween(a, b domain.Vec3) float64 {
	c := dot(a, b) / (norm(a) * norm(b))
	c = math.Max(-1, math.Min(1, c)) // guard against rounding just past +-1
	return deg(math.Acos(c))
}

// WGS-84 ellipsoid: the standard shape of the Earth used by GPS and maps.
const (
	wgs84A  = 6378.137              // equatorial radius, km
	wgs84F  = 1 / 298.257223563     // flattening
	wgs84E2 = wgs84F * (2 - wgs84F) // eccentricity squared
)

// groundToECEF converts a ground point (geodetic lat/lon, altitude in
// metres) to Earth-fixed coordinates in km. It also returns the local
// "up" direction (unit normal to the ellipsoid), used for the horizon test.
func groundToECEF(g domain.GroundPoint) (pos, up domain.Vec3) {
	lat, lon := rad(g.LatDeg), rad(g.LonDeg)
	h := g.AltM / 1000 // metres -> km
	sinLat, cosLat := math.Sin(lat), math.Cos(lat)
	n := wgs84A / math.Sqrt(1-wgs84E2*sinLat*sinLat) // radius of curvature
	pos = domain.Vec3{
		X: (n + h) * cosLat * math.Cos(lon),
		Y: (n + h) * cosLat * math.Sin(lon),
		Z: (n*(1-wgs84E2) + h) * sinLat,
	}
	up = domain.Vec3{X: cosLat * math.Cos(lon), Y: cosLat * math.Sin(lon), Z: sinLat}
	return pos, up
}

// imagingGeometry describes how a satellite sees a target at one moment.
type imagingGeometry struct {
	OffNadirDeg  float64 // angle between straight down and the line to the target
	ElevationDeg float64 // satellite's elevation as seen from the target
	Side         domain.LookSide
	Ascending    bool
}

// geometry computes the imaging geometry from the satellite state and the
// target position (all ECEF).
//
//   - Nadir direction: from the satellite towards the Earth's centre (-satPos).
//   - Off-nadir: angle between nadir and the satellite->target line.
//   - Elevation: angle of the target->satellite line above the target's
//     local horizon; must be > 0 or the Earth is in the way.
//   - Look side: (velocity x lineOfSight) . nadir > 0 means RIGHT.
//     Check with a picture: satellite over the equator moving north, target
//     to the east. East is on the right when you face north. The formula
//     gives a positive number for that case (see TestGeometry_LookSide).
//   - Ascending: moving north, i.e. the Z (north) velocity is positive.
func geometry(satPos, satVel, tgtPos, tgtUp domain.Vec3) imagingGeometry {
	nadir := neg(satPos)
	los := sub(tgtPos, satPos) // line of sight, satellite -> target
	toSat := neg(los)          // target -> satellite

	elev := 90 - angleBetween(toSat, tgtUp)
	side := domain.LookLeft
	if dot(cross(satVel, los), nadir) > 0 {
		side = domain.LookRight
	}
	return imagingGeometry{
		OffNadirDeg:  angleBetween(nadir, los),
		ElevationDeg: elev,
		Side:         side,
		Ascending:    satVel.Z > 0,
	}
}
