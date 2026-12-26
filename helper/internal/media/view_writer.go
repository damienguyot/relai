package media

import (
	"bufio"
	"io"
)

// Taille du tampon d'ecriture vers le stdin de ffmpeg : les NAL H264 (<= 16 Kio
// chacun) sont regroupes dans ce tampon et vides au marqueur de fin d'image.
// Si une image depasse 64 Kio, bufio vide automatiquement des blocs de 64 Kio
// avant le flush final ; une grande ecriture directe n'est pas fractionnee.
const viewPipeBufferBytes = 64 << 10

// viewFrameWriter tamponne les NAL/IVF d'une image et les envoie a ffmpeg lors
// du flush de fin de trame (marqueur RTP). Le buffer est possede par la
// goroutine de reception de la piste ; aucun acces concurrent.
type viewFrameWriter struct {
	bw *bufio.Writer
}

func newViewFrameWriter(w io.Writer) *viewFrameWriter {
	return &viewFrameWriter{bw: bufio.NewWriterSize(w, viewPipeBufferBytes)}
}

func (w *viewFrameWriter) Write(p []byte) (int, error) {
	return w.bw.Write(p)
}

func (w *viewFrameWriter) Flush() error {
	return w.bw.Flush()
}
