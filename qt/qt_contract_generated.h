// Code genere par helper/cmd/qt-contract-gen depuis docs/contracts/qt-bridge.json.
// Ne pas editer manuellement : lancer scripts\relai.bat contracts.
// clang-format off
#pragma once

#include <QJsonArray>
#include <QJsonObject>
#include <QJsonValue>
#include <QMap>
#include <QString>
#include <QStringList>
#include <QVector>
#include <cstdint>
#include <optional>

namespace qt_contract {

inline constexpr char kAccessibility[] = "accessibility";
inline constexpr char kActive[] = "active";
inline constexpr char kAudio[] = "audio";
inline constexpr char kAudioApps[] = "audioApps";
inline constexpr char kAudioBitrateKbps[] = "audioBitrateKbps";
inline constexpr char kAudioMode[] = "audioMode";
inline constexpr char kAudioMuted[] = "audioMuted";
inline constexpr char kBackend[] = "backend";
inline constexpr char kBitrate[] = "bitrate";
inline constexpr char kBitrateKbps[] = "bitrateKbps";
inline constexpr char kBnw[] = "bnw";
inline constexpr char kBytesReceived[] = "bytesReceived";
inline constexpr char kBytesRetransmitted[] = "bytesRetransmitted";
inline constexpr char kCameras[] = "cameras";
inline constexpr char kCaptured[] = "captured";
inline constexpr char kCapturedTotal[] = "capturedTotal";
inline constexpr char kClientId[] = "clientId";
inline constexpr char kCodec[] = "codec";
inline constexpr char kConnected[] = "connected";
inline constexpr char kDebug[] = "debug";
inline constexpr char kDecodeTimeMs[] = "decodeTimeMs";
inline constexpr char kDecoder[] = "decoder";
inline constexpr char kDropped[] = "dropped";
inline constexpr char kEncoded[] = "encoded";
inline constexpr char kEncodedTotal[] = "encodedTotal";
inline constexpr char kExcludeTeamSpeak[] = "excludeTeamSpeak";
inline constexpr char kFps[] = "fps";
inline constexpr char kFrameTimeAvgMs[] = "frameTimeAvgMs";
inline constexpr char kFrameTimeJitterMs[] = "frameTimeJitterMs";
inline constexpr char kFrameTimeMs[] = "frameTimeMs";
inline constexpr char kHardware[] = "hardware";
inline constexpr char kHardwareCodecs[] = "hardwareCodecs";
inline constexpr char kHardwarePending[] = "hardwarePending";
inline constexpr char kHeight[] = "height";
inline constexpr char kHideCursor[] = "hideCursor";
inline constexpr char kId[] = "id";
inline constexpr char kKind[] = "kind";
inline constexpr char kLabel[] = "label";
inline constexpr char kLanguage[] = "language";
inline constexpr char kLastStream[] = "lastStream";
inline constexpr char kLeft[] = "left";
inline constexpr char kMasterVolume[] = "masterVolume";
inline constexpr char kMonitors[] = "monitors";
inline constexpr char kName[] = "name";
inline constexpr char kOn[] = "on";
inline constexpr char kPacketLossPct[] = "packetLossPct";
inline constexpr char kPacketsReceived[] = "packetsReceived";
inline constexpr char kPacketsRetransmitted[] = "packetsRetransmitted";
inline constexpr char kPaused[] = "paused";
inline constexpr char kPeers[] = "peers";
inline constexpr char kPending[] = "pending";
inline constexpr char kPid[] = "pid";
inline constexpr char kPlayStreamStartSound[] = "playStreamStartSound";
inline constexpr char kPlayStreamStopSound[] = "playStreamStopSound";
inline constexpr char kPluginVersion[] = "pluginVersion";
inline constexpr char kPublishAccessibility[] = "publishAccessibility";
inline constexpr char kPublishActive[] = "publishActive";
inline constexpr char kPublishAudio[] = "publishAudio";
inline constexpr char kPublishBitrate[] = "publishBitrate";
inline constexpr char kPublishCodec[] = "publishCodec";
inline constexpr char kPublishDebug[] = "publishDebug";
inline constexpr char kPublishFps[] = "publishFps";
inline constexpr char kPublishHardware[] = "publishHardware";
inline constexpr char kPublishName[] = "publishName";
inline constexpr char kPublishPaused[] = "publishPaused";
inline constexpr char kPublishResolution[] = "publishResolution";
inline constexpr char kPublishStartedAt[] = "publishStartedAt";
inline constexpr char kPublishStatus[] = "publishStatus";
inline constexpr char kPublishViewerLimit[] = "publishViewerLimit";
inline constexpr char kPublishViewers[] = "publishViewers";
inline constexpr char kRequests[] = "requests";
inline constexpr char kResolution[] = "resolution";
inline constexpr char kRetransmitPct[] = "retransmitPct";
inline constexpr char kSamples[] = "samples";
inline constexpr char kSelfClientId[] = "selfClientId";
inline constexpr char kSent[] = "sent";
inline constexpr char kSentBytesTotal[] = "sentBytesTotal";
inline constexpr char kSentTotal[] = "sentTotal";
inline constexpr char kShareAudio[] = "shareAudio";
inline constexpr char kShareAudioDefault[] = "shareAudioDefault";
inline constexpr char kShowUpdateAlert[] = "showUpdateAlert";
inline constexpr char kSkipped[] = "skipped";
inline constexpr char kSoundBank[] = "soundBank";
inline constexpr char kSource[] = "source";
inline constexpr char kStreamStartSoundFile[] = "streamStartSoundFile";
inline constexpr char kStreamStopSoundFile[] = "streamStopSoundFile";
inline constexpr char kStreamer[] = "streamer";
inline constexpr char kStreams[] = "streams";
inline constexpr char kT[] = "t";
inline constexpr char kTitle[] = "title";
inline constexpr char kTlsVersion[] = "tlsVersion";
inline constexpr char kTop[] = "top";
inline constexpr char kUpdateVersion[] = "updateVersion";
inline constexpr char kVideoCodec[] = "videoCodec";
inline constexpr char kViewName[] = "viewName";
inline constexpr char kViewStatus[] = "viewStatus";
inline constexpr char kViewed[] = "viewed";
inline constexpr char kViewerLimit[] = "viewerLimit";
inline constexpr char kViewingId[] = "viewingId";
inline constexpr char kVolume[] = "volume";
inline constexpr char kWidth[] = "width";
inline constexpr char kWindows[] = "windows";

inline constexpr char kCmdListSources[] = "list_sources";
inline constexpr char kCmdHardwareCodecs[] = "hardware_codecs";
inline constexpr char kCmdVideoInfo[] = "video_info";
inline constexpr char kCmdStreamStats[] = "stream_stats";
inline constexpr char kCmdWatch[] = "watch";
inline constexpr char kCmdLeave[] = "leave";
inline constexpr char kCmdSetSound[] = "set_sound";
inline constexpr char kCmdSetVolume[] = "set_volume";
inline constexpr char kCmdSetOptions[] = "set_options";
inline constexpr char kCmdShare[] = "share";
inline constexpr char kCmdStopShare[] = "stop_share";
inline constexpr char kCmdTogglePause[] = "toggle_pause";
inline constexpr char kCmdUpdateStream[] = "update_stream";
inline constexpr char kCmdAccept[] = "accept";
inline constexpr char kCmdDeny[] = "deny";

struct CaptureSource {
    QString kind;
    QString title;
    QString name;
    int left = 0;
    int top = 0;
    int width = 0;
    int height = 0;
    bool hideCursor = false;
};

struct IdPayload {
    QString id;
};

struct LastStream {
    QString name;
    QString resolution;
    int fps = 0;
    QString videoCodec;
    bool hardware = false;
    int bitrate = 0;
    int audioBitrateKbps = 0;
    int accessibility = 0;
    int viewerLimit = 0;
    bool audio = false;
    QString audioMode;
    int masterVolume = 0;
    bool hideCursor = false;
    bool debug = false;
};

struct MonitorOption {
    QString label;
    CaptureSource source;
};

struct OptionsPayload {
    bool shareAudio = false;
    bool excludeTeamSpeak = false;
    bool playStreamStartSound = false;
    bool playStreamStopSound = false;
    QString streamStartSoundFile;
    QString streamStopSoundFile;
    QString language;
    bool showUpdateAlert = false;
};

struct PublishAudioApp {
    quint32 pid = 0;
    QString name;
    int volume = 0;
};

struct PublishStatsSample {
    qint64 t = 0;
    quint64 captured = 0;
    quint64 encoded = 0;
    quint64 sent = 0;
    quint64 paused = 0;
    quint64 dropped = 0;
    quint64 bnw = 0;
    quint64 skipped = 0;
    quint64 audio = 0;
    quint64 viewed = 0;
    int peers = 0;
    int pending = 0;
    quint64 capturedTotal = 0;
    quint64 encodedTotal = 0;
    quint64 sentTotal = 0;
    quint64 sentBytesTotal = 0;
    double bitrateKbps = 0.0;
    double frameTimeMs = 0.0;
};

struct PublishStats {
    bool active = false;
    int fps = 0;
    int bitrate = 0;
    QString codec;
    QString backend;
    QVector<PublishStatsSample> samples;
};

struct RequestItem {
    QString id;
    QString label;
};

struct SharePayload {
    QString name;
    CaptureSource source;
    QString resolution;
    int fps = 0;
    QString videoCodec;
    bool hardware = false;
    int bitrate = 0;
    int audioBitrateKbps = 0;
    int accessibility = 0;
    int viewerLimit = 0;
    bool audio = false;
    QString audioMode;
    int masterVolume = 0;
    QVector<PublishAudioApp> audioApps;
    bool debug = false;
};

struct SoundPayload {
    bool on = false;
};

struct SourceApp {
    quint32 pid = 0;
    QString name;
};

struct Sources {
    QVector<MonitorOption> monitors;
    QStringList windows;
    QStringList cameras;
    QVector<SourceApp> audioApps;
    QMap<QString, QString> hardwareCodecs;
    bool hardwarePending = false;
};

struct StreamItem {
    QString id;
    QString label;
    QString name;
    quint16 clientId = 0;
    QString streamer;
    int accessibility = 0;
};

struct State {
    bool connected = false;
    quint16 selfClientId = 0;
    QVector<StreamItem> streams;
    QVector<RequestItem> requests;
    std::optional<LastStream> lastStream;
    bool playStreamStartSound = false;
    bool playStreamStopSound = false;
    QString streamStartSoundFile;
    QString streamStopSoundFile;
    QStringList soundBank;
    QString viewingId;
    QString viewName;
    QString viewStatus;
    bool publishActive = false;
    bool publishPaused = false;
    qint64 publishStartedAt = 0;
    QString publishStatus;
    QString publishName;
    int publishAccessibility = 0;
    int publishViewerLimit = 0;
    int publishBitrate = 0;
    int publishFps = 0;
    QString publishResolution;
    QString publishCodec;
    bool publishHardware = false;
    bool publishAudio = false;
    QStringList publishViewers;
    bool publishDebug = false;
    bool audioMuted = false;
    bool shareAudioDefault = false;
    bool excludeTeamSpeak = false;
    int volume = 0;
    QString language;
    QString pluginVersion;
    bool showUpdateAlert = false;
    QString updateVersion;
};

struct UpdateStreamPayload {
    QString name;
    int accessibility = 0;
    int viewerLimit = 0;
    int bitrate = 0;
    int fps = 0;
    QString resolution;
    bool debug = false;
};

struct VideoInfo {
    QString decoder;
    QString tlsVersion;
    double bitrateKbps = 0.0;
    double packetLossPct = 0.0;
    double frameTimeAvgMs = 0.0;
    double frameTimeJitterMs = 0.0;
    double retransmitPct = 0.0;
    double decodeTimeMs = 0.0;
    quint64 packetsReceived = 0;
    quint64 bytesReceived = 0;
    quint64 packetsRetransmitted = 0;
    quint64 bytesRetransmitted = 0;
};

struct VolumePayload {
    int volume = 0;
};

inline CaptureSource parseCaptureSource(const QJsonObject& o) {
    CaptureSource out;
    out.kind = o.value(QLatin1String(kKind)).toString();
    out.title = o.value(QLatin1String(kTitle)).toString();
    out.name = o.value(QLatin1String(kName)).toString();
    out.left = o.value(QLatin1String(kLeft)).toInt();
    out.top = o.value(QLatin1String(kTop)).toInt();
    out.width = o.value(QLatin1String(kWidth)).toInt();
    out.height = o.value(QLatin1String(kHeight)).toInt();
    out.hideCursor = o.value(QLatin1String(kHideCursor)).toBool();
    return out;
}

inline IdPayload parseIdPayload(const QJsonObject& o) {
    IdPayload out;
    out.id = o.value(QLatin1String(kId)).toString();
    return out;
}

inline LastStream parseLastStream(const QJsonObject& o) {
    LastStream out;
    out.name = o.value(QLatin1String(kName)).toString();
    out.resolution = o.value(QLatin1String(kResolution)).toString();
    out.fps = o.value(QLatin1String(kFps)).toInt();
    out.videoCodec = o.value(QLatin1String(kVideoCodec)).toString();
    out.hardware = o.value(QLatin1String(kHardware)).toBool();
    out.bitrate = o.value(QLatin1String(kBitrate)).toInt();
    out.audioBitrateKbps = o.value(QLatin1String(kAudioBitrateKbps)).toInt();
    out.accessibility = o.value(QLatin1String(kAccessibility)).toInt();
    out.viewerLimit = o.value(QLatin1String(kViewerLimit)).toInt();
    out.audio = o.value(QLatin1String(kAudio)).toBool();
    out.audioMode = o.value(QLatin1String(kAudioMode)).toString();
    out.masterVolume = o.value(QLatin1String(kMasterVolume)).toInt();
    out.hideCursor = o.value(QLatin1String(kHideCursor)).toBool();
    out.debug = o.value(QLatin1String(kDebug)).toBool();
    return out;
}

inline MonitorOption parseMonitorOption(const QJsonObject& o) {
    MonitorOption out;
    out.label = o.value(QLatin1String(kLabel)).toString();
    out.source = parseCaptureSource(o.value(QLatin1String(kSource)).toObject());
    return out;
}

inline OptionsPayload parseOptionsPayload(const QJsonObject& o) {
    OptionsPayload out;
    out.shareAudio = o.value(QLatin1String(kShareAudio)).toBool();
    out.excludeTeamSpeak = o.value(QLatin1String(kExcludeTeamSpeak)).toBool();
    out.playStreamStartSound = o.value(QLatin1String(kPlayStreamStartSound)).toBool();
    out.playStreamStopSound = o.value(QLatin1String(kPlayStreamStopSound)).toBool();
    out.streamStartSoundFile = o.value(QLatin1String(kStreamStartSoundFile)).toString();
    out.streamStopSoundFile = o.value(QLatin1String(kStreamStopSoundFile)).toString();
    out.language = o.value(QLatin1String(kLanguage)).toString();
    out.showUpdateAlert = o.value(QLatin1String(kShowUpdateAlert)).toBool();
    return out;
}

inline PublishAudioApp parsePublishAudioApp(const QJsonObject& o) {
    PublishAudioApp out;
    out.pid = static_cast<quint32>(o.value(QLatin1String(kPid)).toDouble());
    out.name = o.value(QLatin1String(kName)).toString();
    out.volume = o.value(QLatin1String(kVolume)).toInt();
    return out;
}

inline PublishStatsSample parsePublishStatsSample(const QJsonObject& o) {
    PublishStatsSample out;
    out.t = static_cast<qint64>(o.value(QLatin1String(kT)).toDouble());
    out.captured = static_cast<quint64>(o.value(QLatin1String(kCaptured)).toDouble());
    out.encoded = static_cast<quint64>(o.value(QLatin1String(kEncoded)).toDouble());
    out.sent = static_cast<quint64>(o.value(QLatin1String(kSent)).toDouble());
    out.paused = static_cast<quint64>(o.value(QLatin1String(kPaused)).toDouble());
    out.dropped = static_cast<quint64>(o.value(QLatin1String(kDropped)).toDouble());
    out.bnw = static_cast<quint64>(o.value(QLatin1String(kBnw)).toDouble());
    out.skipped = static_cast<quint64>(o.value(QLatin1String(kSkipped)).toDouble());
    out.audio = static_cast<quint64>(o.value(QLatin1String(kAudio)).toDouble());
    out.viewed = static_cast<quint64>(o.value(QLatin1String(kViewed)).toDouble());
    out.peers = o.value(QLatin1String(kPeers)).toInt();
    out.pending = o.value(QLatin1String(kPending)).toInt();
    out.capturedTotal = static_cast<quint64>(o.value(QLatin1String(kCapturedTotal)).toDouble());
    out.encodedTotal = static_cast<quint64>(o.value(QLatin1String(kEncodedTotal)).toDouble());
    out.sentTotal = static_cast<quint64>(o.value(QLatin1String(kSentTotal)).toDouble());
    out.sentBytesTotal = static_cast<quint64>(o.value(QLatin1String(kSentBytesTotal)).toDouble());
    out.bitrateKbps = o.value(QLatin1String(kBitrateKbps)).toDouble();
    out.frameTimeMs = o.value(QLatin1String(kFrameTimeMs)).toDouble();
    return out;
}

inline PublishStats parsePublishStats(const QJsonObject& o) {
    PublishStats out;
    out.active = o.value(QLatin1String(kActive)).toBool();
    out.fps = o.value(QLatin1String(kFps)).toInt();
    out.bitrate = o.value(QLatin1String(kBitrate)).toInt();
    out.codec = o.value(QLatin1String(kCodec)).toString();
    out.backend = o.value(QLatin1String(kBackend)).toString();
    const QJsonArray samplesArray = o.value(QLatin1String(kSamples)).toArray();
    for (const QJsonValue& v : samplesArray)
        out.samples.append(parsePublishStatsSample(v.toObject()));
    return out;
}

inline RequestItem parseRequestItem(const QJsonObject& o) {
    RequestItem out;
    out.id = o.value(QLatin1String(kId)).toString();
    out.label = o.value(QLatin1String(kLabel)).toString();
    return out;
}

inline SharePayload parseSharePayload(const QJsonObject& o) {
    SharePayload out;
    out.name = o.value(QLatin1String(kName)).toString();
    out.source = parseCaptureSource(o.value(QLatin1String(kSource)).toObject());
    out.resolution = o.value(QLatin1String(kResolution)).toString();
    out.fps = o.value(QLatin1String(kFps)).toInt();
    out.videoCodec = o.value(QLatin1String(kVideoCodec)).toString();
    out.hardware = o.value(QLatin1String(kHardware)).toBool();
    out.bitrate = o.value(QLatin1String(kBitrate)).toInt();
    out.audioBitrateKbps = o.value(QLatin1String(kAudioBitrateKbps)).toInt();
    out.accessibility = o.value(QLatin1String(kAccessibility)).toInt();
    out.viewerLimit = o.value(QLatin1String(kViewerLimit)).toInt();
    out.audio = o.value(QLatin1String(kAudio)).toBool();
    out.audioMode = o.value(QLatin1String(kAudioMode)).toString();
    out.masterVolume = o.value(QLatin1String(kMasterVolume)).toInt();
    const QJsonArray audioAppsArray = o.value(QLatin1String(kAudioApps)).toArray();
    for (const QJsonValue& v : audioAppsArray)
        out.audioApps.append(parsePublishAudioApp(v.toObject()));
    out.debug = o.value(QLatin1String(kDebug)).toBool();
    return out;
}

inline SoundPayload parseSoundPayload(const QJsonObject& o) {
    SoundPayload out;
    out.on = o.value(QLatin1String(kOn)).toBool();
    return out;
}

inline SourceApp parseSourceApp(const QJsonObject& o) {
    SourceApp out;
    out.pid = static_cast<quint32>(o.value(QLatin1String(kPid)).toDouble());
    out.name = o.value(QLatin1String(kName)).toString();
    return out;
}

inline Sources parseSources(const QJsonObject& o) {
    Sources out;
    const QJsonArray monitorsArray = o.value(QLatin1String(kMonitors)).toArray();
    for (const QJsonValue& v : monitorsArray)
        out.monitors.append(parseMonitorOption(v.toObject()));
    const QJsonArray windowsArray = o.value(QLatin1String(kWindows)).toArray();
    for (const QJsonValue& v : windowsArray)
        out.windows.append(v.toString());
    const QJsonArray camerasArray = o.value(QLatin1String(kCameras)).toArray();
    for (const QJsonValue& v : camerasArray)
        out.cameras.append(v.toString());
    const QJsonArray audioAppsArray = o.value(QLatin1String(kAudioApps)).toArray();
    for (const QJsonValue& v : audioAppsArray)
        out.audioApps.append(parseSourceApp(v.toObject()));
    const QJsonObject out_hardwareCodecsObj = o.value(QLatin1String(kHardwareCodecs)).toObject();
    for (auto it = out_hardwareCodecsObj.begin(); it != out_hardwareCodecsObj.end(); ++it)
        out.hardwareCodecs.insert(it.key(), it.value().toString());
    out.hardwarePending = o.value(QLatin1String(kHardwarePending)).toBool();
    return out;
}

inline StreamItem parseStreamItem(const QJsonObject& o) {
    StreamItem out;
    out.id = o.value(QLatin1String(kId)).toString();
    out.label = o.value(QLatin1String(kLabel)).toString();
    out.name = o.value(QLatin1String(kName)).toString();
    out.clientId = static_cast<quint16>(o.value(QLatin1String(kClientId)).toInt());
    out.streamer = o.value(QLatin1String(kStreamer)).toString();
    out.accessibility = o.value(QLatin1String(kAccessibility)).toInt();
    return out;
}

inline State parseState(const QJsonObject& o) {
    State out;
    out.connected = o.value(QLatin1String(kConnected)).toBool();
    out.selfClientId = static_cast<quint16>(o.value(QLatin1String(kSelfClientId)).toInt());
    const QJsonArray streamsArray = o.value(QLatin1String(kStreams)).toArray();
    for (const QJsonValue& v : streamsArray)
        out.streams.append(parseStreamItem(v.toObject()));
    const QJsonArray requestsArray = o.value(QLatin1String(kRequests)).toArray();
    for (const QJsonValue& v : requestsArray)
        out.requests.append(parseRequestItem(v.toObject()));
    if (o.value(QLatin1String(kLastStream)).isObject())
        out.lastStream = parseLastStream(o.value(QLatin1String(kLastStream)).toObject());
    out.playStreamStartSound = o.value(QLatin1String(kPlayStreamStartSound)).toBool();
    out.playStreamStopSound = o.value(QLatin1String(kPlayStreamStopSound)).toBool();
    out.streamStartSoundFile = o.value(QLatin1String(kStreamStartSoundFile)).toString();
    out.streamStopSoundFile = o.value(QLatin1String(kStreamStopSoundFile)).toString();
    const QJsonArray soundBankArray = o.value(QLatin1String(kSoundBank)).toArray();
    for (const QJsonValue& v : soundBankArray)
        out.soundBank.append(v.toString());
    out.viewingId = o.value(QLatin1String(kViewingId)).toString();
    out.viewName = o.value(QLatin1String(kViewName)).toString();
    out.viewStatus = o.value(QLatin1String(kViewStatus)).toString();
    out.publishActive = o.value(QLatin1String(kPublishActive)).toBool();
    out.publishPaused = o.value(QLatin1String(kPublishPaused)).toBool();
    out.publishStartedAt = static_cast<qint64>(o.value(QLatin1String(kPublishStartedAt)).toDouble());
    out.publishStatus = o.value(QLatin1String(kPublishStatus)).toString();
    out.publishName = o.value(QLatin1String(kPublishName)).toString();
    out.publishAccessibility = o.value(QLatin1String(kPublishAccessibility)).toInt();
    out.publishViewerLimit = o.value(QLatin1String(kPublishViewerLimit)).toInt();
    out.publishBitrate = o.value(QLatin1String(kPublishBitrate)).toInt();
    out.publishFps = o.value(QLatin1String(kPublishFps)).toInt();
    out.publishResolution = o.value(QLatin1String(kPublishResolution)).toString();
    out.publishCodec = o.value(QLatin1String(kPublishCodec)).toString();
    out.publishHardware = o.value(QLatin1String(kPublishHardware)).toBool();
    out.publishAudio = o.value(QLatin1String(kPublishAudio)).toBool();
    const QJsonArray publishViewersArray = o.value(QLatin1String(kPublishViewers)).toArray();
    for (const QJsonValue& v : publishViewersArray)
        out.publishViewers.append(v.toString());
    out.publishDebug = o.value(QLatin1String(kPublishDebug)).toBool();
    out.audioMuted = o.value(QLatin1String(kAudioMuted)).toBool();
    out.shareAudioDefault = o.value(QLatin1String(kShareAudioDefault)).toBool();
    out.excludeTeamSpeak = o.value(QLatin1String(kExcludeTeamSpeak)).toBool();
    out.volume = o.value(QLatin1String(kVolume)).toInt();
    out.language = o.value(QLatin1String(kLanguage)).toString();
    out.pluginVersion = o.value(QLatin1String(kPluginVersion)).toString();
    out.showUpdateAlert = o.value(QLatin1String(kShowUpdateAlert)).toBool();
    out.updateVersion = o.value(QLatin1String(kUpdateVersion)).toString();
    return out;
}

inline UpdateStreamPayload parseUpdateStreamPayload(const QJsonObject& o) {
    UpdateStreamPayload out;
    out.name = o.value(QLatin1String(kName)).toString();
    out.accessibility = o.value(QLatin1String(kAccessibility)).toInt();
    out.viewerLimit = o.value(QLatin1String(kViewerLimit)).toInt();
    out.bitrate = o.value(QLatin1String(kBitrate)).toInt();
    out.fps = o.value(QLatin1String(kFps)).toInt();
    out.resolution = o.value(QLatin1String(kResolution)).toString();
    out.debug = o.value(QLatin1String(kDebug)).toBool();
    return out;
}

inline VideoInfo parseVideoInfo(const QJsonObject& o) {
    VideoInfo out;
    out.decoder = o.value(QLatin1String(kDecoder)).toString();
    out.tlsVersion = o.value(QLatin1String(kTlsVersion)).toString();
    out.bitrateKbps = o.value(QLatin1String(kBitrateKbps)).toDouble();
    out.packetLossPct = o.value(QLatin1String(kPacketLossPct)).toDouble();
    out.frameTimeAvgMs = o.value(QLatin1String(kFrameTimeAvgMs)).toDouble();
    out.frameTimeJitterMs = o.value(QLatin1String(kFrameTimeJitterMs)).toDouble();
    out.retransmitPct = o.value(QLatin1String(kRetransmitPct)).toDouble();
    out.decodeTimeMs = o.value(QLatin1String(kDecodeTimeMs)).toDouble();
    out.packetsReceived = static_cast<quint64>(o.value(QLatin1String(kPacketsReceived)).toDouble());
    out.bytesReceived = static_cast<quint64>(o.value(QLatin1String(kBytesReceived)).toDouble());
    out.packetsRetransmitted = static_cast<quint64>(o.value(QLatin1String(kPacketsRetransmitted)).toDouble());
    out.bytesRetransmitted = static_cast<quint64>(o.value(QLatin1String(kBytesRetransmitted)).toDouble());
    return out;
}

inline VolumePayload parseVolumePayload(const QJsonObject& o) {
    VolumePayload out;
    out.volume = o.value(QLatin1String(kVolume)).toInt();
    return out;
}

inline QJsonObject toJson(const CaptureSource& p) {
    QJsonObject obj;
    obj.insert(QLatin1String(kKind), p.kind);
    obj.insert(QLatin1String(kTitle), p.title);
    obj.insert(QLatin1String(kName), p.name);
    obj.insert(QLatin1String(kLeft), p.left);
    obj.insert(QLatin1String(kTop), p.top);
    obj.insert(QLatin1String(kWidth), p.width);
    obj.insert(QLatin1String(kHeight), p.height);
    obj.insert(QLatin1String(kHideCursor), p.hideCursor);
    return obj;
}

inline QJsonObject toJson(const IdPayload& p) {
    QJsonObject obj;
    obj.insert(QLatin1String(kId), p.id);
    return obj;
}

inline QJsonObject toJson(const OptionsPayload& p) {
    QJsonObject obj;
    obj.insert(QLatin1String(kShareAudio), p.shareAudio);
    obj.insert(QLatin1String(kExcludeTeamSpeak), p.excludeTeamSpeak);
    obj.insert(QLatin1String(kPlayStreamStartSound), p.playStreamStartSound);
    obj.insert(QLatin1String(kPlayStreamStopSound), p.playStreamStopSound);
    obj.insert(QLatin1String(kStreamStartSoundFile), p.streamStartSoundFile);
    obj.insert(QLatin1String(kStreamStopSoundFile), p.streamStopSoundFile);
    obj.insert(QLatin1String(kLanguage), p.language);
    obj.insert(QLatin1String(kShowUpdateAlert), p.showUpdateAlert);
    return obj;
}

inline QJsonObject toJson(const PublishAudioApp& p) {
    QJsonObject obj;
    obj.insert(QLatin1String(kPid), static_cast<double>(p.pid));
    obj.insert(QLatin1String(kName), p.name);
    obj.insert(QLatin1String(kVolume), p.volume);
    return obj;
}

inline QJsonObject toJson(const SharePayload& p) {
    QJsonObject obj;
    obj.insert(QLatin1String(kName), p.name);
    obj.insert(QLatin1String(kSource), toJson(p.source));
    obj.insert(QLatin1String(kResolution), p.resolution);
    obj.insert(QLatin1String(kFps), p.fps);
    obj.insert(QLatin1String(kVideoCodec), p.videoCodec);
    obj.insert(QLatin1String(kHardware), p.hardware);
    obj.insert(QLatin1String(kBitrate), p.bitrate);
    obj.insert(QLatin1String(kAudioBitrateKbps), p.audioBitrateKbps);
    obj.insert(QLatin1String(kAccessibility), p.accessibility);
    obj.insert(QLatin1String(kViewerLimit), p.viewerLimit);
    obj.insert(QLatin1String(kAudio), p.audio);
    obj.insert(QLatin1String(kAudioMode), p.audioMode);
    obj.insert(QLatin1String(kMasterVolume), p.masterVolume);
    QJsonArray arrAudioApps;
    for (const auto& item : p.audioApps)
        arrAudioApps.append(toJson(item));
    obj.insert(QLatin1String(kAudioApps), arrAudioApps);
    obj.insert(QLatin1String(kDebug), p.debug);
    return obj;
}

inline QJsonObject toJson(const SoundPayload& p) {
    QJsonObject obj;
    obj.insert(QLatin1String(kOn), p.on);
    return obj;
}

inline QJsonObject toJson(const UpdateStreamPayload& p) {
    QJsonObject obj;
    obj.insert(QLatin1String(kName), p.name);
    obj.insert(QLatin1String(kAccessibility), p.accessibility);
    obj.insert(QLatin1String(kViewerLimit), p.viewerLimit);
    obj.insert(QLatin1String(kBitrate), p.bitrate);
    obj.insert(QLatin1String(kFps), p.fps);
    obj.insert(QLatin1String(kResolution), p.resolution);
    obj.insert(QLatin1String(kDebug), p.debug);
    return obj;
}

inline QJsonObject toJson(const VolumePayload& p) {
    QJsonObject obj;
    obj.insert(QLatin1String(kVolume), p.volume);
    return obj;
}

} // namespace qt_contract
// clang-format on
