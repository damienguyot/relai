#pragma once

#include <QImage>

namespace relaiqt {

// FrameRenderer convertit une trame BGRA rangees de bas en haut (format des
// BMP ffmpeg) en QImage RGB32 rangees de haut en bas. Deux emplacements
// alternent : le widget detient l'image du tick precedent pendant que la
// suivante est ecrite dans l'autre emplacement. Un emplacement encore partage
// (plusieurs widgets ou image conservee par un appelant) est remplace au lieu
// d'etre modifie, ce qui preserve l'immutabilite des QImage deja distribuees.
// Utilisation reservee au thread GUI Qt.
class FrameRenderer {
public:
    FrameRenderer() = default;

    // Retourne une image partageant les donnees d'un emplacement interne.
    // L'appelant ne doit pas modifier l'image retournee. Retourne une image
    // nulle si src est nul ou les dimensions invalides.
    QImage render(const unsigned char* src, int w, int h);

    // Libere les deux emplacements (arret du module, changement de session).
    void clear();

private:
    QImage slots_[2];
    int next_ = 0;
};

} // namespace relaiqt
