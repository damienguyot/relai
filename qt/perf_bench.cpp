// Microbenchmark C++ du chemin image Qt : copie Go -> C++ (relaiqt_set_frame),
// allocation/copie QImage par tick (pollFrame actuel) et alternatives.
// Compile et execute par scripts\relai.bat bench-cpp avec Qt 5.15.2 / MSVC 2019.
#include <QImage>

#include "frame_renderer.h"

#include <algorithm>
#include <chrono>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <string>
#include <vector>

namespace {

using Clock = std::chrono::steady_clock;

struct Stats {
    double p50Us = 0;
    double p95Us = 0;
    double p99Us = 0;
    double maxUs = 0;
    double meanUs = 0;
};

double toUs(Clock::duration d) {
    return std::chrono::duration<double, std::micro>(d).count();
}

Stats percentiles(std::vector<double> samples) {
    std::sort(samples.begin(), samples.end());
    Stats s;
    if (samples.empty())
        return s;
    const size_t n = samples.size();
    auto at = [&](double p) {
        size_t idx = static_cast<size_t>(p * static_cast<double>(n - 1) + 0.5);
        if (idx >= n)
            idx = n - 1;
        return samples[idx];
    };
    s.p50Us = at(0.50);
    s.p95Us = at(0.95);
    s.p99Us = at(0.99);
    s.maxUs = samples.back();
    double sum = 0;
    for (double v : samples)
        sum += v;
    s.meanUs = sum / static_cast<double>(n);
    return s;
}

void report(const std::string& name, const Stats& s) {
    std::printf("PERFTAIL cpp_%s p50=%.1fus p95=%.1fus p99=%.1fus max=%.1fus mean=%.1fus\n", name.c_str(), s.p50Us,
                s.p95Us, s.p99Us, s.maxUs, s.meanUs);
}

volatile unsigned char g_sink = 0;

} // namespace

int main() {
    constexpr int w = 1920;
    constexpr int h = 1080;
    constexpr size_t bytes = static_cast<size_t>(w) * h * 4;
    constexpr int iterations = 300;

    std::vector<unsigned char> src(bytes, 0x5a);
    std::vector<unsigned char> dst(bytes, 0);
    std::vector<unsigned char> display(bytes, 0);
    for (size_t i = 0; i < bytes; i += 4096)
        src[i] = static_cast<unsigned char>(i);

    std::vector<double> copySamples, allocCopySamples, wrapperSamples, persistentSharedSamples, rawRowCopySamples,
        pingPongSamples;
    copySamples.reserve(iterations);
    allocCopySamples.reserve(iterations);
    wrapperSamples.reserve(iterations);
    persistentSharedSamples.reserve(iterations);
    rawRowCopySamples.reserve(iterations);
    pingPongSamples.reserve(iterations);

    // 1. relaiqt_set_frame : copie memoire Go -> buffer C++ reutilise.
    for (int i = 0; i < iterations; ++i) {
        const auto t0 = Clock::now();
        std::memcpy(dst.data(), src.data(), bytes);
        const auto t1 = Clock::now();
        g_sink = static_cast<unsigned char>(g_sink ^ dst[bytes - 1]);
        copySamples.push_back(toUs(t1 - t0));
    }

    // 2. pollFrame actuel : allocation QImage + copie rangee inversee.
    for (int i = 0; i < iterations; ++i) {
        const auto t0 = Clock::now();
        QImage img(w, h, QImage::Format_RGB32);
        for (int y = 0; y < h; ++y) {
            std::memcpy(img.scanLine(y), src.data() + static_cast<size_t>(h - 1 - y) * w * 4,
                        static_cast<size_t>(w) * 4);
        }
        const auto t1 = Clock::now();
        g_sink = static_cast<unsigned char>(g_sink ^ img.constScanLine(0)[0]);
        allocCopySamples.push_back(toUs(t1 - t0));
    }

    // 3. Alternative sans copie : QImage externe encapsulant un buffer stable.
    for (int i = 0; i < iterations; ++i) {
        const auto t0 = Clock::now();
        QImage wrapper(src.data(), w, h, w * 4, QImage::Format_RGB32);
        const auto t1 = Clock::now();
        g_sink = static_cast<unsigned char>(g_sink ^ wrapper.constScanLine(0)[0]);
        wrapperSamples.push_back(toUs(t1 - t0));
    }

    // 4. Reutilisation naive d'un QImage partage avec le widget (detach Qt).
    QImage base(w, h, QImage::Format_RGB32);
    for (int i = 0; i < iterations; ++i) {
        const auto t0 = Clock::now();
        QImage shared = base; // simule frame_ = image dans VideoWidget
        for (int y = 0; y < h; ++y) {
            std::memcpy(base.scanLine(y), src.data() + static_cast<size_t>(h - 1 - y) * w * 4,
                        static_cast<size_t>(w) * 4);
        }
        const auto t1 = Clock::now();
        g_sink = static_cast<unsigned char>(g_sink ^ shared.constScanLine(0)[0]);
        persistentSharedSamples.push_back(toUs(t1 - t0));
    }

    // 5. Copie rangee inversee seule dans un buffer brut reutilise (sans
    // allocation QImage) : borne basse d'une reutilisation de display buffer.
    for (int i = 0; i < iterations; ++i) {
        const auto t0 = Clock::now();
        for (int y = 0; y < h; ++y) {
            std::memcpy(display.data() + static_cast<size_t>(y) * w * 4,
                        src.data() + static_cast<size_t>(h - 1 - y) * w * 4, static_cast<size_t>(w) * 4);
        }
        const auto t1 = Clock::now();
        g_sink = static_cast<unsigned char>(g_sink ^ display[0]);
        rawRowCopySamples.push_back(toUs(t1 - t0));
    }

    // 6. Double tampon QImage (FrameRenderer) : le widget detient l'image
    // precedente pendant que la suivante est ecrite dans l'autre emplacement.
    {
        relaiqt::FrameRenderer renderer;
        QImage displayed;
        for (int i = 0; i < iterations; ++i) {
            const auto t0 = Clock::now();
            QImage next = renderer.render(src.data(), w, h);
            displayed = next;
            const auto t1 = Clock::now();
            g_sink = static_cast<unsigned char>(g_sink ^ displayed.constBits()[0]);
            pingPongSamples.push_back(toUs(t1 - t0));
        }
    }

    report("set_frame_memcpy_1080p", percentiles(copySamples));
    report("pollframe_qimage_alloc_copy_1080p", percentiles(allocCopySamples));
    report("pingpong_qimage_copy_1080p", percentiles(pingPongSamples));
    report("raw_rowcopy_persistent_1080p", percentiles(rawRowCopySamples));
    report("qimage_external_wrapper_1080p", percentiles(wrapperSamples));
    report("qimage_shared_detach_copy_1080p", percentiles(persistentSharedSamples));
    return 0;
}
