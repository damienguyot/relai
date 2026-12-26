package media

// Bornes de securite appliquees aux images decodees et recues du reseau.
// Elles couvrent les flux 4K/5K et multi-ecrans raisonnables (16 Mi px,
// 8192 px de cote, 64 MiB BGRA) tout en empechant les allocations et
// multiplications debordantes issues d'un pair malveillant.
const (
	MaxFrameDimension = 8192
	MaxFramePixels    = 16 << 20
	MaxFrameBytes     = MaxFramePixels * 4
)

// FrameBytes retourne la taille BGRA attendue pour des dimensions valides.
// La multiplication est faite en int64 puis comparee aux bornes.
func FrameBytes(w, h int) (int, bool) {
	if w <= 0 || h <= 0 || w > MaxFrameDimension || h > MaxFrameDimension {
		return 0, false
	}
	px := int64(w) * int64(h)
	if px <= 0 || px > MaxFramePixels {
		return 0, false
	}
	bytes := px * 4
	if bytes <= 0 || bytes > MaxFrameBytes {
		return 0, false
	}
	return int(bytes), true
}

// ValidFrame verifie qu'une Frame decodee est saine avant publication vers
// l'UI (dimensions bornees et Pix de taille suffisante).
func ValidFrame(f *Frame) bool {
	if f == nil {
		return false
	}
	bytes, ok := FrameBytes(f.W, f.H)
	return ok && len(f.Pix) >= bytes
}
