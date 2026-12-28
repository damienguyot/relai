#include "stream_stats.h"
#include "qt_contract_generated.h"
#include "i18n.h"

#include <QFont>
#include <QFontMetrics>
#include <QGridLayout>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLabel>
#include <QPainter>
#include <QPainterPath>
#include <QScrollArea>
#include <QTimer>
#include <QVBoxLayout>

#include <cmath>

#include "qt_shared.h"

namespace {

constexpr int kMaxStatsSamples = 120;

QColor adaptColor(const QColor& color, const Theme& theme) {
    if (theme.content.lightness() > 128)
        return color.darker(170);
    return color;
}

QJsonValue jval(const QJsonObject& o, const char* key) {
    return o.value(QLatin1String(key));
}

double jnum(const QJsonObject& o, const char* key) {
    return jval(o, key).toDouble();
}

QString formatNumber(double value) {
    if (value <= 0)
        return QStringLiteral("0");
    if (value < 10 && value != std::floor(value))
        return QString::number(value, 'f', 1);
    return QString::number(std::llround(value));
}

QString formatKbps(double kbps) {
    if (kbps <= 0)
        return trText("0 kb/s");
    if (kbps >= 1000.0)
        return QString::number(kbps / 1000.0, 'f', 2) + trText(" Mb/s");
    return QString::number(kbps, 'f', 0) + trText(" kb/s");
}

} // namespace

StatsChart::StatsChart(const Theme& theme, Mode mode, QWidget* parent) : QWidget(parent), theme_(theme), mode_(mode) {
    setSizePolicy(QSizePolicy::Expanding, QSizePolicy::Fixed);
    setFixedHeight(172);
    setObjectName(QStringLiteral("relaiStatsChart"));
}

void StatsChart::configure(const QString& title, const QString& unit, const QList<StatsSeriesDef>& defs, double target,
                           const QString& targetLabel) {
    title_ = title;
    unit_ = unit;
    target_ = target;
    targetLabel_ = targetLabel;
    series_.clear();
    for (const StatsSeriesDef& def : defs)
        series_.append(Series{def.name, def.color, {}});
    sampleCount_ = 0;
    update();
}

void StatsChart::setData(const QVector<QVector<double>>& values) {
    for (int i = 0; i < series_.size(); ++i) {
        if (i < values.size())
            series_[i].values = values.at(i);
        else
            series_[i].values.clear();
    }
    sampleCount_ = 0;
    if (!series_.isEmpty())
        sampleCount_ = series_.first().values.size();
    for (const Series& s : series_)
        sampleCount_ = qMax(sampleCount_, s.values.size());
    setProperty("sampleCount", sampleCount_);
    update();
}

void StatsChart::clearData() {
    for (Series& s : series_)
        s.values.clear();
    sampleCount_ = 0;
    setProperty("sampleCount", 0);
    update();
}

QSize StatsChart::minimumSizeHint() const {
    return QSize(220, 172);
}

QSize StatsChart::sizeHint() const {
    return QSize(360, 172);
}

void StatsChart::paintEvent(QPaintEvent* event) {
    Q_UNUSED(event);
    QPainter p(this);
    p.setRenderHint(QPainter::Antialiasing, true);

    const QColor card = mixColor(theme_.content, theme_.text, 0.045);
    const QColor grid = mixColor(theme_.content, theme_.text, 0.13);
    const QColor border = theme_.border;
    const QRectF cardRect(0.5, 0.5, width() - 1.0, height() - 1.0);
    p.setPen(QPen(border, 1.0));
    p.setBrush(card);
    p.drawRoundedRect(cardRect, 4.0, 4.0);

    QFont titleFont(QString::fromLatin1("Segoe UI"));
    titleFont.setPointSizeF(9.0);
    titleFont.setWeight(QFont::DemiBold);
    p.setFont(titleFont);
    p.setPen(theme_.text);
    QFontMetrics titleMetrics(titleFont);
    p.drawText(QPointF(12.0, 19.0), titleMetrics.elidedText(title_, Qt::ElideRight, width() - 24));
    if (!unit_.isEmpty()) {
        const int titleWidth = titleMetrics.horizontalAdvance(title_);
        QFont unitFont(QString::fromLatin1("Segoe UI"));
        unitFont.setPointSizeF(8.0);
        p.setFont(unitFont);
        p.setPen(theme_.muted);
        p.drawText(QPointF(12.0 + titleWidth + 7.0, 19.0), unit_);
    }

    // Legende sur une ligne sous le titre, avec la valeur courante.
    QFont legendFont(QString::fromLatin1("Segoe UI"));
    legendFont.setPointSizeF(8.0);
    p.setFont(legendFont);
    const QFontMetrics legendMetrics(legendFont);
    double lx = 12.0;
    const double ly = 34.0;
    for (const Series& s : series_) {
        const QString valueText = s.values.isEmpty() ? QStringLiteral("-") : formatNumber(s.values.last());
        const QString label = s.name + QStringLiteral(" ") + valueText;
        const double textW = legendMetrics.horizontalAdvance(label);
        if (lx + 14.0 + textW > width() - 10.0 && lx > 12.0)
            break;
        p.setPen(QPen(s.color, 2.0));
        p.drawLine(QPointF(lx, ly - 3.0), QPointF(lx + 10.0, ly - 3.0));
        p.setPen(theme_.muted);
        p.drawText(QPointF(lx + 14.0, ly), label);
        lx += 14.0 + textW + 12.0;
    }

    const QRectF plot(38.0, 44.0, qMax(10, width() - 48), qMax(20, height() - 62));
    p.setPen(QPen(grid, 1.0));
    p.drawLine(plot.left(), plot.bottom(), plot.right(), plot.bottom());
    p.drawLine(plot.left(), plot.top(), plot.left(), plot.bottom());

    double maxValue = 0.0;
    if (mode_ == Mode::StackedBars) {
        for (int i = 0; i < sampleCount_; ++i) {
            double sum = 0.0;
            for (const Series& s : series_)
                if (i < s.values.size())
                    sum += qMax(0.0, s.values.at(i));
            maxValue = qMax(maxValue, sum);
        }
    } else {
        for (const Series& s : series_)
            for (double v : s.values)
                maxValue = qMax(maxValue, v);
    }
    if (target_ > 0)
        maxValue = qMax(maxValue, target_);
    if (maxValue <= 0.0)
        maxValue = 1.0;
    double yMax = maxValue * 1.12;
    if (yMax <= 2.0)
        yMax = std::ceil(yMax);
    else if (yMax <= 20.0)
        yMax = std::ceil(yMax / 2.0) * 2.0;
    else
        yMax = std::ceil(yMax / 10.0) * 10.0;

    QFont tickFont(QString::fromLatin1("Segoe UI"));
    tickFont.setPointSizeF(7.5);
    p.setFont(tickFont);
    for (int tick = 0; tick <= 2; ++tick) {
        const double v = yMax * tick / 2.0;
        const double y = plot.bottom() - plot.height() * v / yMax;
        if (tick > 0) {
            p.setPen(QPen(grid, 1.0, Qt::DotLine));
            p.drawLine(plot.left(), y, plot.right(), y);
        }
        p.setPen(theme_.muted);
        p.drawText(QRectF(0.0, y - 7.0, plot.left() - 6.0, 14.0), Qt::AlignRight | Qt::AlignVCenter, formatNumber(v));
    }

    if (target_ > 0.0) {
        const double y = plot.bottom() - plot.height() * target_ / yMax;
        p.setPen(QPen(mixColor(theme_.muted, theme_.content, 0.25), 1.0, Qt::DashLine));
        p.drawLine(plot.left(), y, plot.right(), y);
        if (!targetLabel_.isEmpty()) {
            p.setPen(theme_.muted);
            p.drawText(QRectF(plot.left() + 4.0, y - 13.0, plot.width() - 8.0, 12.0), Qt::AlignRight | Qt::AlignVCenter,
                       targetLabel_);
        }
    }

    if (sampleCount_ <= 0) {
        QFont emptyFont(QString::fromLatin1("Segoe UI"));
        emptyFont.setPointSizeF(8.5);
        p.setFont(emptyFont);
        p.setPen(theme_.muted);
        p.drawText(plot, Qt::AlignCenter, trText("En attente de mesures..."));
        return;
    }

    const double step = plot.width() / qMax(1, kMaxStatsSamples - 1);
    auto xAt = [&](int i) { return plot.right() - (sampleCount_ - 1 - i) * step; };
    auto yAt = [&](double v) { return plot.bottom() - plot.height() * qBound(0.0, v, yMax) / yMax; };

    if (mode_ == Mode::StackedBars) {
        const double slot = plot.width() / kMaxStatsSamples;
        const double barW = qMax(2.0, slot * 0.72);
        for (int i = 0; i < sampleCount_; ++i) {
            const double x = plot.right() - (sampleCount_ - i) * slot + (slot - barW) / 2.0;
            double acc = 0.0;
            for (const Series& s : series_) {
                const double v = i < s.values.size() ? qMax(0.0, s.values.at(i)) : 0.0;
                if (v <= 0.0)
                    continue;
                const double y0 = yAt(acc + v);
                const double y1 = yAt(acc);
                p.fillRect(QRectF(x, y0, barW, qMax(0.0, y1 - y0)), s.color);
                acc += v;
            }
        }
    } else {
        for (const Series& s : series_) {
            if (s.values.isEmpty())
                continue;
            QPainterPath path;
            for (int i = 0; i < s.values.size(); ++i) {
                const QPointF pt(xAt(i), yAt(s.values.at(i)));
                if (i == 0)
                    path.moveTo(pt);
                else
                    path.lineTo(pt);
            }
            p.setPen(QPen(s.color, 1.8));
            p.setBrush(Qt::NoBrush);
            p.drawPath(path);
            const QPointF last(xAt(s.values.size() - 1), yAt(s.values.last()));
            p.setPen(Qt::NoPen);
            p.setBrush(s.color);
            p.drawEllipse(last, 2.0, 2.0);
        }
    }

    if (sampleCount_ > 1) {
        p.setFont(tickFont);
        p.setPen(theme_.muted);
        p.drawText(QRectF(plot.left(), plot.bottom() + 2.0, 120.0, 12.0), Qt::AlignLeft | Qt::AlignVCenter,
                   QStringLiteral("-%1s").arg(sampleCount_ - 1));
        p.drawText(QRectF(plot.right() - 70.0, plot.bottom() + 2.0, 70.0, 12.0), Qt::AlignRight | Qt::AlignVCenter,
                   QStringLiteral("maintenant"));
    }
}

StreamStatsPage::StreamStatsPage(const Theme& theme, QWidget* parent) : QWidget(parent), theme_(theme) {
    setObjectName(QStringLiteral("relaiStreamStatsPage"));
    setAttribute(Qt::WA_StyledBackground, true);

    auto* outer = new QVBoxLayout(this);
    outer->setContentsMargins(0, 0, 0, 0);
    outer->setSpacing(0);

    auto* scroll = new QScrollArea(this);
    scroll->setObjectName(QStringLiteral("relaiStatsScroll"));
    scroll->setWidgetResizable(true);
    scroll->setFrameShape(QFrame::NoFrame);
    scroll->setHorizontalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
    scroll->setStyleSheet(
        QStringLiteral("QScrollArea#relaiStatsScroll { background: transparent; }"
                       "QScrollArea#relaiStatsScroll > QWidget > QWidget { background: transparent; }"));
    outer->addWidget(scroll);

    auto* content = new QWidget(scroll);
    content->setObjectName(QStringLiteral("relaiStatsContent"));
    content->setAttribute(Qt::WA_StyledBackground, true);
    content->setStyleSheet(QStringLiteral("#relaiStatsContent { background: transparent; }"));
    auto* lay = new QVBoxLayout(content);
    lay->setContentsMargins(12, 12, 12, 12);
    lay->setSpacing(10);

    readout_ = new QLabel(content);
    readout_->setObjectName(QStringLiteral("relaiStatsReadout"));
    readout_->setStyleSheet(QStringLiteral("color: %1; font-size: 10pt; font-weight: 600;").arg(theme_.text.name()));
    totals_ = new QLabel(content);
    totals_->setObjectName(QStringLiteral("relaiStatsTotals"));
    totals_->setStyleSheet(QStringLiteral("color: %1; font-size: 8.5pt;").arg(theme_.muted.name()));
    lay->addWidget(readout_);
    lay->addWidget(totals_);

    const QColor captured = adaptColor(theme_.accent, theme_);
    const QColor encoded = adaptColor(QColor(QStringLiteral("#3fb950")), theme_);
    const QColor sent = adaptColor(QColor(QStringLiteral("#d29922")), theme_);
    const QColor paused = adaptColor(QColor(QStringLiteral("#8b949e")), theme_);
    const QColor dropped = adaptColor(QColor(QStringLiteral("#f85149")), theme_);
    const QColor bnw = adaptColor(QColor(QStringLiteral("#db6d28")), theme_);
    const QColor skipped = adaptColor(QColor(QStringLiteral("#56d4dd")), theme_);
    const QColor bitrate = adaptColor(QColor(QStringLiteral("#58a6ff")), theme_);
    const QColor frameTime = adaptColor(QColor(QStringLiteral("#f778ba")), theme_);

    fpsChart_ = new StatsChart(theme_, StatsChart::Mode::Lines, content);
    fpsChart_->setObjectName(QStringLiteral("relaiStatsFpsChart"));
    fpsChart_->configure(
        trText("Cadence vid\u00e9o"), trText("trames/s"),
        {{trText("Captur\u00e9es"), captured}, {trText("Encod\u00e9es"), encoded}, {trText("Envoy\u00e9es"), sent}},
        60.0, trText("cible 60"));

    dropChart_ = new StatsChart(theme_, StatsChart::Mode::StackedBars, content);
    dropChart_->setObjectName(QStringLiteral("relaiStatsDropChart"));
    dropChart_->configure(trText("Trames non envoy\u00e9es"), trText("par seconde"),
                          {{trText("Pause"), paused},
                           {trText("Abandons"), dropped},
                           {trText("Buffer"), bnw},
                           {trText("Capture"), skipped}});

    bitrateChart_ = new StatsChart(theme_, StatsChart::Mode::Lines, content);
    bitrateChart_->setObjectName(QStringLiteral("relaiStatsBitrateChart"));
    bitrateChart_->configure(trText("D\u00e9bit vid\u00e9o"), QStringLiteral("kb/s"),
                             {{trText("D\u00e9bit"), bitrate}});

    frameTimeChart_ = new StatsChart(theme_, StatsChart::Mode::Lines, content);
    frameTimeChart_->setObjectName(QStringLiteral("relaiStatsFrameTimeChart"));
    frameTimeChart_->configure(trText("Temps de trame"), QStringLiteral("ms"), {{trText("Temps de trame"), frameTime}});

    auto* grid = new QGridLayout();
    grid->setContentsMargins(0, 0, 0, 0);
    grid->setHorizontalSpacing(10);
    grid->setVerticalSpacing(10);
    grid->addWidget(fpsChart_, 0, 0);
    grid->addWidget(dropChart_, 0, 1);
    grid->addWidget(bitrateChart_, 1, 0);
    grid->addWidget(frameTimeChart_, 1, 1);
    grid->setColumnStretch(0, 1);
    grid->setColumnStretch(1, 1);
    lay->addLayout(grid);

    lay->addStretch(1);
    scroll->setWidget(content);

    readout_->setText(trText("Hors publication"));
    totals_->setText(QString());
    fpsChart_->setData({});
    dropChart_->setData({});
    bitrateChart_->setData({});
    frameTimeChart_->setData({});

    timer_ = new QTimer(this);
    timer_->setInterval(500);
    connect(timer_, &QTimer::timeout, this, [this]() { refresh(); });
}

void StreamStatsPage::setActive(bool active) {
    active_ = active;
    if (active && timer_) {
        if (!timer_->isActive())
            timer_->start();
        refresh();
    } else if (!active) {
        if (timer_)
            timer_->stop();
        readout_->setText(trText("Hors publication"));
        totals_->setText(QString());
    }
}

void StreamStatsPage::refresh() {
    if (!active_)
        return;
    const QString resp = qtCommand(QLatin1String(qt_contract::kCmdStreamStats));
    const QJsonObject obj = QJsonDocument::fromJson(resp.toUtf8()).object();
    const double targetFps = jnum(obj, qt_contract::kFps);
    if (targetFps > 0 && fpsChart_) {
        QList<StatsSeriesDef> defs = {{trText("Captur\u00e9es"), adaptColor(theme_.accent, theme_)},
                                      {trText("Encod\u00e9es"), adaptColor(QColor(QStringLiteral("#3fb950")), theme_)},
                                      {trText("Envoy\u00e9es"), adaptColor(QColor(QStringLiteral("#d29922")), theme_)}};
        fpsChart_->configure(trText("Cadence vid\u00e9o"), trText("trames/s"), defs, targetFps,
                             trText("cible %1").arg(qRound(targetFps)));
    }
    const double targetBitrateKbps = jnum(obj, qt_contract::kBitrate) / 1000.0;
    if (targetBitrateKbps > 0 && bitrateChart_) {
        bitrateChart_->configure(trText("D\u00e9bit vid\u00e9o"), QStringLiteral("kb/s"),
                                 {{trText("D\u00e9bit"), adaptColor(QColor(QStringLiteral("#58a6ff")), theme_)}},
                                 targetBitrateKbps, trText("cible ") + formatKbps(targetBitrateKbps));
    }
    if (targetFps > 0 && frameTimeChart_) {
        const double targetMs = 1000.0 / targetFps;
        frameTimeChart_->configure(trText("Temps de trame"), QStringLiteral("ms"),
                                   {{trText("Temps de trame"), adaptColor(QColor(QStringLiteral("#f778ba")), theme_)}},
                                   targetMs, trText("cible %1 ms").arg(QString::number(targetMs, 'f', 1)));
    }
    const QJsonArray samples = jval(obj, qt_contract::kSamples).toArray();
    if (samples.isEmpty()) {
        readout_->setText(trText("En attente de mesures..."));
        totals_->setText(QString());
        fpsChart_->setData({});
        dropChart_->setData({});
        bitrateChart_->setData({});
        frameTimeChart_->setData({});
        return;
    }

    QVector<double> cap, enc, sent, paused, dropped, bnw, skipped, bitrate, frameTime;
    const int count = qMin(samples.size(), kMaxStatsSamples);
    cap.reserve(count);
    enc.reserve(count);
    sent.reserve(count);
    paused.reserve(count);
    dropped.reserve(count);
    bnw.reserve(count);
    skipped.reserve(count);
    bitrate.reserve(count);
    frameTime.reserve(count);
    const int first = samples.size() - count;
    for (int i = first; i < samples.size(); ++i) {
        const QJsonObject s = samples.at(i).toObject();
        cap.append(jnum(s, qt_contract::kCaptured));
        enc.append(jnum(s, qt_contract::kEncoded));
        sent.append(jnum(s, qt_contract::kSent));
        paused.append(jnum(s, qt_contract::kPaused));
        dropped.append(jnum(s, qt_contract::kDropped));
        bnw.append(jnum(s, qt_contract::kBnw));
        skipped.append(jnum(s, qt_contract::kSkipped));
        bitrate.append(jnum(s, qt_contract::kBitrateKbps));
        frameTime.append(jnum(s, qt_contract::kFrameTimeMs));
    }
    const QJsonObject last = samples.last().toObject();
    const double lastCap = jnum(last, qt_contract::kCaptured);
    const double lastEnc = jnum(last, qt_contract::kEncoded);
    const double lastSent = jnum(last, qt_contract::kSent);
    const double lastBitrate = jnum(last, qt_contract::kBitrateKbps);
    const double lastFrameTime = jnum(last, qt_contract::kFrameTimeMs);
    readout_->setText(trText("%1 captur\u00e9es/s  |  %2 encod\u00e9es/s  |  %3 envoy\u00e9es/s  |  %4  |  %5 ms")
                          .arg(formatNumber(lastCap), formatNumber(lastEnc), formatNumber(lastSent),
                               formatKbps(lastBitrate), QString::number(lastFrameTime, 'f', 1)));
    totals_->setText(
        trText("Total %1 trames  |  %2 envoy\u00e9es  |  %3 abandons")
            .arg(formatNumber(jnum(last, qt_contract::kCapturedTotal)),
                 formatNumber(jnum(last, qt_contract::kSentTotal)),
                 formatNumber(jnum(last, qt_contract::kCapturedTotal) - jnum(last, qt_contract::kSentTotal) > 0
                                  ? jnum(last, qt_contract::kCapturedTotal) - jnum(last, qt_contract::kSentTotal)
                                  : 0.0)));

    fpsChart_->setData({cap, enc, sent});
    dropChart_->setData({paused, dropped, bnw, skipped});
    bitrateChart_->setData({bitrate});
    frameTimeChart_->setData({frameTime});
}
