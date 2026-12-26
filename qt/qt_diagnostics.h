#pragma once

#include <QString>

class QObject;
class QStackedWidget;
class QWidget;

QString qtClassName(QObject* object);
QWidget* qtFindMainWindow();
void qtDumpTreeTo(const QString& path);
void qtScheduleDiagnosticCaptures(QWidget* pane, QStackedWidget* stack);
void qtResetDiagnosticsAfterShutdown();
