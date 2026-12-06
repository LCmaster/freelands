package stage

import "math"

// Vec3 represents a 3D point or vector in right-handed Y-up world space (matching Three.js).
type Vec3 struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

func (v Vec3) Add(other Vec3) Vec3 {
	return Vec3{X: v.X + other.X, Y: v.Y + other.Y, Z: v.Z + other.Z}
}

func (v Vec3) Sub(other Vec3) Vec3 {
	return Vec3{X: v.X - other.X, Y: v.Y - other.Y, Z: v.Z - other.Z}
}

func (v Vec3) Scale(s float64) Vec3 {
	return Vec3{X: v.X * s, Y: v.Y * s, Z: v.Z * s}
}

func (v Vec3) Mul(other Vec3) Vec3 {
	return Vec3{X: v.X * other.X, Y: v.Y * other.Y, Z: v.Z * other.Z}
}

func (v Vec3) Dot(other Vec3) float64 {
	return v.X*other.X + v.Y*other.Y + v.Z*other.Z
}

func (v Vec3) Cross(other Vec3) Vec3 {
	return Vec3{
		X: v.Y*other.Z - v.Z*other.Y,
		Y: v.Z*other.X - v.X*other.Z,
		Z: v.X*other.Y - v.Y*other.X,
	}
}

func (v Vec3) LengthSq() float64 {
	return v.X*v.X + v.Y*v.Y + v.Z*v.Z
}

func (v Vec3) Length() float64 {
	return math.Sqrt(v.LengthSq())
}

func (v Vec3) Normalize() Vec3 {
	l := v.Length()
	if l == 0 {
		return Vec3{}
	}
	return Vec3{X: v.X / l, Y: v.Y / l, Z: v.Z / l}
}

func (v Vec3) DistanceSqTo(other Vec3) float64 {
	return v.Sub(other).LengthSq()
}

func (v Vec3) DistanceTo(other Vec3) float64 {
	return math.Sqrt(v.DistanceSqTo(other))
}

// Quat represents a 3D orientation quaternion (matching Three.js x, y, z, w order).
type Quat struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
	W float64 `json:"w"`
}

func QuatIdentity() Quat {
	return Quat{W: 1}
}

func QuatFromAxisAngle(axis Vec3, radians float64) Quat {
	n := axis.Normalize()
	if n.LengthSq() == 0 {
		return QuatIdentity()
	}
	half := radians * 0.5
	s, c := math.Sincos(half)
	return Quat{
		X: n.X * s,
		Y: n.Y * s,
		Z: n.Z * s,
		W: c,
	}
}

func QuatFromYaw(radians float64) Quat {
	s, c := math.Sincos(radians * 0.5)
	return Quat{Y: s, W: c}
}

// Intrinsic XYZ Euler order in degrees (matching Three.js THREE.Euler default).
func QuatFromEulerDegrees(deg Vec3) Quat {
	const degToRad = math.Pi / 180.0
	sx, cx := math.Sincos(deg.X * degToRad * 0.5)
	sy, cy := math.Sincos(deg.Y * degToRad * 0.5)
	sz, cz := math.Sincos(deg.Z * degToRad * 0.5)
	return Quat{
		X: sx*cy*cz + cx*sy*sz,
		Y: cx*sy*cz - sx*cy*sz,
		Z: cx*cy*sz + sx*sy*cz,
		W: cx*cy*cz - sx*sy*sz,
	}.Normalize()
}

func (q Quat) Normalize() Quat {
	l := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if l == 0 {
		return QuatIdentity()
	}
	return Quat{X: q.X / l, Y: q.Y / l, Z: q.Z / l, W: q.W / l}
}

func (q Quat) Conjugate() Quat {
	return Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: q.W}
}

func (q Quat) Mul(other Quat) Quat {
	return Quat{
		X: q.W*other.X + q.X*other.W + q.Y*other.Z - q.Z*other.Y,
		Y: q.W*other.Y - q.X*other.Z + q.Y*other.W + q.Z*other.X,
		Z: q.W*other.Z + q.X*other.Y - q.Y*other.X + q.Z*other.W,
		W: q.W*other.W - q.X*other.X - q.Y*other.Y - q.Z*other.Z,
	}
}

func (q Quat) RotateVec3(v Vec3) Vec3 {
	u := Vec3{X: q.X, Y: q.Y, Z: q.Z}
	t := u.Cross(v).Scale(2)
	return v.Add(t.Scale(q.W)).Add(u.Cross(t))
}

func (q Quat) Yaw() float64 {
	f := q.RotateVec3(Vec3{Z: 1})
	return math.Atan2(f.X, f.Z)
}

type Transform struct {
	Position Vec3 `json:"position"`
	Rotation Quat `json:"rotation"`
	Scale    Vec3 `json:"scale"`
}

func (Transform) ComponentName() string { return "transform" }

func NewTransform(pos Vec3) Transform {
	return Transform{
		Position: pos,
		Rotation: QuatIdentity(),
		Scale:    Vec3{X: 1, Y: 1, Z: 1},
	}
}

func (t Transform) Forward() Vec3 {
	return t.Rotation.RotateVec3(Vec3{Z: 1})
}

func (t *Transform) LookAt(target Vec3) {
	dx := target.X - t.Position.X
	dz := target.Z - t.Position.Z
	if dx == 0 && dz == 0 {
		return
	}
	t.Rotation = QuatFromYaw(math.Atan2(dx, dz))
}

func (t Transform) Combine(parent Transform) Transform {
	scaledLocal := parent.Scale.Mul(t.Position)
	return Transform{
		Position: parent.Position.Add(parent.Rotation.RotateVec3(scaledLocal)),
		Rotation: parent.Rotation.Mul(t.Rotation).Normalize(),
		Scale:    parent.Scale.Mul(t.Scale),
	}
}
