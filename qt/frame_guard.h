#pragma once

#include <cstddef>
#include <cstdint>

// Bornes synchronisees avec helper/internal/media/frame_limits.go : une
// trame recue du reseau ne doit jamais provoquer de multiplication debordante
// ni une allocation geante dans le processus TS3.
namespace relaiqt {

constexpr int kMaxFrameDimension = 8192;
constexpr uint64_t kMaxFramePixels = 16ull * 1024ull * 1024ull;
constexpr size_t kMaxFrameBytes = static_cast<size_t>(kMaxFramePixels * 4ull);
// Intervalle du timer Qt qui copie la derniere trame Go vers QImage : 8 ms
// precis couvre 125 fps (contre ~30 fps avec l'ancien timer a 33 ms), sans
// copier lorsqu'aucune nouvelle trame n'est disponible.
constexpr int kFramePollIntervalMs = 8;

inline bool validateFrameSize(int w, int h, size_t* outBytes) {
    if (w <= 0 || h <= 0 || w > kMaxFrameDimension || h > kMaxFrameDimension) {
        return false;
    }
    const uint64_t px = static_cast<uint64_t>(w) * static_cast<uint64_t>(h);
    if (px == 0 || px > kMaxFramePixels) {
        return false;
    }
    const uint64_t bytes = px * 4ull;
    if (bytes == 0 || bytes > kMaxFrameBytes) {
        return false;
    }
    if (outBytes)
        *outBytes = static_cast<size_t>(bytes);
    return true;
}

} // namespace relaiqt
