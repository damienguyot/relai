#include "video_info.h"
#include "qt_contract_generated.h"
#include "i18n.h"
#include "theme.h"

#include <QGridLayout>
#include <QLabel>
#include <QTimer>
#include <QVBoxLayout>

namespace {

constexpr double kKilo = 1024.0;
constexpr double kMega = 1024.0 * 1024.0;
constexpr double kGiga = 1024.0 * 1024.0 * 1024.0;

QString formatBytes(double bytes) {
    if (bytes < 0)
        bytes = 0;
    if (bytes < kMega)
        return QString::number(bytes / kKilo, 'f', 1) + trText(" KB");
    if (bytes < kGiga)
        return QString::number(bytes / kMega, 'f', 2) + trText(" MB");
    return QString::number(bytes / kGiga, 'f', 2) + trText(" GB");
}

QString formatBitrate(double kbps) {
    if (kbps < 0)
        kbps = 0;
    if (kbps >= 1000.0)
        return QString::number(kbps / 1000.0, 'f', 2) + trText(" Mb/s");
    return QString::number(kbps, 'f', 0) + trText(" kb/s");
}

} // namespace

VideoInfoWindow::VideoInfoWindow(QWidget* parent, const Theme& theme)
    : QWidget(parent, Qt::Tool | Qt::WindowTitleHint | Qt::WindowCloseButtonHint) {
    setObjectName(QStringLiteral("relaiVideoInfoWindow"));
    setWindowTitle(trText("Information vid\xC3\xA9"
                          "o"));
    setAttribute(Qt::WA_StyledBackground, true);
    setAttribute(Qt::WA_DeleteOnClose, true);
    setMinimumWidth(390);

    auto* root = new QVBoxLayout(this);
    root->setContentsMargins(16, 14, 16, 14);
    root->setSpacing(12);

    auto* title = new QLabel(trText("Information vid\xC3\xA9"
                                    "o"),
                             this);
    title->setObjectName(QStringLiteral("relaiVideoInfoTitle"));
    root->addWidget(title);

    auto* grid = new QGridLayout();
    grid->setContentsMargins(0, 0, 0, 0);
    grid->setHorizontalSpacing(18);
    grid->setVerticalSpacing(7);
    grid->setColumnStretch(1, 1);

    int row = 0;
    auto addRow = [&](const QString& label, const QString& objectName) -> QLabel* {
        auto* name = new QLabel(label, this);
        name->setObjectName(QStringLiteral("relaiVideoInfoLabel"));
        auto* value = new QLabel(QStringLiteral("-"), this);
        value->setObjectName(objectName);
        value->setProperty("videoInfoValue", true);
        value->setAlignment(Qt::AlignRight | Qt::AlignVCenter);
        value->setTextInteractionFlags(Qt::TextSelectableByMouse);
        grid->addWidget(name, row, 0);
        grid->addWidget(value, row, 1);
        ++row;
        return value;
    };

    bitrate_ = addRow(trText("D\xC3\xA9"
                             "bit"),
                      QStringLiteral("relaiVideoInfoBitrate"));
    packetLoss_ = addRow(trText("Perte de paquets"), QStringLiteral("relaiVideoInfoPacketLoss"));
    frameTime_ = addRow(trText("Fluctuation frametime"), QStringLiteral("relaiVideoInfoFrameTime"));
    retransmitRate_ = addRow(trText("Taux de retransmission"), QStringLiteral("relaiVideoInfoRetransmitRate"));
    decodeTime_ = addRow(trText("Temps de d\xC3\xA9"
                                "codage"),
                         QStringLiteral("relaiVideoInfoDecodeTime"));
    packetsReceived_ = addRow(trText("Paquets re\xC3\xA7"
                                     "us"),
                              QStringLiteral("relaiVideoInfoPacketsReceived"));
    bytesReceived_ = addRow(trText("Taille re\xC3\xA7"
                                   "ue"),
                            QStringLiteral("relaiVideoInfoBytesReceived"));
    packetsRetransmitted_ = addRow(trText("Paquets retransmis"), QStringLiteral("relaiVideoInfoPacketsRetransmitted"));
    bytesRetransmitted_ = addRow(trText("Taille retransmise"), QStringLiteral("relaiVideoInfoBytesRetransmitted"));
    decoder_ = addRow(trText("D\xC3\xA9"
                             "codeur"),
                      QStringLiteral("relaiVideoInfoDecoder"));
    tlsVersion_ = addRow(trText("Version TLS"), QStringLiteral("relaiVideoInfoTlsVersion"));

    root->addLayout(grid);
    setStyleSheet(QStringLiteral("QWidget#relaiVideoInfoWindow { background-color: %1; border: 1px solid %2; }"
                                 "QLabel#relaiVideoInfoTitle { color: %3; font-size: 14px; font-weight: 600; }"
                                 "QLabel#relaiVideoInfoLabel { color: %4; font-size: 12px; }"
                                 "QLabel[videoInfoValue=\"true\"] { color: %3; font-size: 12px; font-weight: 500; }")
                      .arg(theme.content.name(), theme.border.name(), theme.text.name(), theme.muted.name()));

    timer_ = new QTimer(this);
    timer_->setInterval(500);
    connect(timer_, &QTimer::timeout, this, [this]() { refresh(); });
    timer_->start();
}

void VideoInfoWindow::setProvider(std::function<QJsonObject()> provider) {
    provider_ = std::move(provider);
    refresh();
}

void VideoInfoWindow::refresh() {
    if (!provider_)
        return;
    const QJsonObject info = provider_();
    const auto str = [&](const char* key) { return info.value(QLatin1String(key)).toString(); };
    const auto num = [&](const char* key) { return info.value(QLatin1String(key)).toDouble(); };
    const auto u64 = [&](const char* key) { return static_cast<quint64>(info.value(QLatin1String(key)).toDouble()); };

    bitrate_->setText(formatBitrate(num(qt_contract::kBitrateKbps)));
    packetLoss_->setText(QString::number(num(qt_contract::kPacketLossPct), 'f', 2) + trText(" %"));
    frameTime_->setText(trText("\xC2\xB1") + QString::number(num(qt_contract::kFrameTimeJitterMs), 'f', 1) +
                        trText(" ms (moy. ") + QString::number(num(qt_contract::kFrameTimeAvgMs), 'f', 1) +
                        trText(" ms)"));
    retransmitRate_->setText(QString::number(num(qt_contract::kRetransmitPct), 'f', 2) + trText(" %"));
    decodeTime_->setText(QString::number(num(qt_contract::kDecodeTimeMs), 'f', 2) + trText(" ms"));
    packetsReceived_->setText(QString::number(u64(qt_contract::kPacketsReceived)));
    bytesReceived_->setText(formatBytes(num(qt_contract::kBytesReceived)));
    packetsRetransmitted_->setText(QString::number(u64(qt_contract::kPacketsRetransmitted)));
    bytesRetransmitted_->setText(formatBytes(num(qt_contract::kBytesRetransmitted)));
    const QString decoder = str(qt_contract::kDecoder);
    decoder_->setText(decoder.isEmpty() ? QStringLiteral("-") : decoder);
    const QString tls = str(qt_contract::kTlsVersion);
    tlsVersion_->setText(tls.isEmpty() ? QStringLiteral("-") : tls);
}
