#include "frame_renderer.h"

#include <cstring>

#include "frame_guard.h"

namespace relaiqt {

QImage FrameRenderer::render(const unsigned char* src, int w, int h) {
    if (!src || !validateFrameSize(w, h, nullptr))
        return QImage();
    const int index = next_;
    next_ ^= 1;
    QImage& slot = slots_[index];
    // isDetached() est vrai quand seul slots_ detient encore les donnees :
    // l'ecriture est alors sans copie ni allocation supplementaire.
    if (slot.width() != w || slot.height() != h || slot.format() != QImage::Format_RGB32 || !slot.isDetached()) {
        slot = QImage(w, h, QImage::Format_RGB32);
        if (slot.isNull())
            return QImage();
    }
    unsigned char* dst = slot.bits();
    if (!dst)
        return QImage();
    const size_t rowBytes = static_cast<size_t>(w) * 4u;
    for (int y = 0; y < h; ++y) {
        const unsigned char* srcRow = src + static_cast<size_t>(h - 1 - y) * rowBytes;
        std::memcpy(dst + static_cast<size_t>(y) * rowBytes, srcRow, rowBytes);
    }
    return slot;
}

void FrameRenderer::clear() {
    slots_[0] = QImage();
    slots_[1] = QImage();
    next_ = 0;
}

} // namespace relaiqt
