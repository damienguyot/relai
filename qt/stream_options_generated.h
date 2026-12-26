// Code genere par helper/cmd/qt-contract-gen depuis internal/streamspec et docs/contracts/qt-bridge.json.
// Ne pas editer manuellement : lancer scripts\relai.bat contracts.
// clang-format off
#pragma once

struct StreamTextOption {
    const char* label;
    const char* value;
};

struct StreamIntOption {
    const char* label;
    int value;
};

struct StreamCodecFpsLimit {
    const char* codec;
    int maxFps;
};

inline constexpr StreamTextOption kStreamResolutionOptions[] = {
    {"360p", "360p"}, {"480p", "480p"}, {"720p", "720p"}, {"1080p", "1080p"}, {"1440p", "1440p"}, {"2160p", "2160p"},
    {"Source", "source"},
};

inline constexpr StreamIntOption kStreamFpsOptions[] = {
    {"15", 15}, {"30", 30}, {"60", 60}, {"90", 90}, {"120", 120},
};

inline constexpr StreamTextOption kStreamCodecOptions[] = {
    {"VP8", "vp8"}, {"VP9", "vp9"}, {"AV1", "av1"}, {"H264", "h264"},
};

inline constexpr StreamCodecFpsLimit kStreamCodecFpsLimits[] = {
    {"vp8", 120}, {"vp9", 120}, {"av1", 120}, {"h264", 60},
};

inline constexpr StreamIntOption kStreamAudioBitrateOptions[] = {
    {"64", 64}, {"96", 96}, {"128", 128}, {"160", 160}, {"192", 192}, {"256", 256},
};

inline constexpr StreamIntOption kStreamAccessibilityOptions[] = {
    {"Publique", 1}, {"Contacts", 2}, {"Privé", 3},
};


inline constexpr const char* kStreamDefaultName = "Partage d'ecran";
inline constexpr int kStreamNameMaxLength = 80;
inline constexpr int kStreamViewerLimitMax = 1000;
inline constexpr int kStreamBitrateMinKbps = 500;
inline constexpr int kStreamBitrateMaxKbps = 20000;
inline constexpr int kStreamBitrateStepKbps = 250;
inline constexpr int kStreamDefaultBitrateKbps = 3000;
inline constexpr int kStreamDefaultFps = 30;
inline constexpr int kStreamMaxFps = 120;
inline constexpr int kStreamDefaultAudioBitrateKbps = 128;
inline constexpr int kStreamAccessibilityMin = 1;
inline constexpr int kStreamAccessibilityMax = 3;
inline constexpr const char* kStreamDefaultResolution = "720p";
inline constexpr const char* kStreamResolutionSource = "source";
inline constexpr const char* kStreamCodecVp8 = "vp8";
inline constexpr const char* kStreamDefaultCodec = "vp8";
// clang-format on
