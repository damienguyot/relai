#include "qt_bridge.h"

#include <QFile>
#include <QJsonDocument>
#include <QJsonObject>
#include <QTextStream>

#include <windows.h>

#include "qt_shared.h"

namespace {
QString g_dataDir;
}

void qtSetDataDir(const QString& dir) {
    g_dataDir = dir;
}

QString qtDataDir() {
    return g_dataDir;
}

void qtLog(const QString& msg) {
    if (g_dataDir.isEmpty())
        return;
    QFile f(g_dataDir + "/qt.log");
    if (!f.open(QIODevice::WriteOnly | QIODevice::Append))
        return;
    QTextStream ts(&f);
    ts.setCodec("UTF-8");
    ts << msg << "\n";
    ts.flush();
    f.close();
}

bool qtDebugMarker(const QString& name) {
    return !g_dataDir.isEmpty() && QFile::exists(g_dataDir + "/" + name);
}

QString qtCommand(const QString& cmd, const QJsonObject& payload) {
    HMODULE mod = GetModuleHandleW(L"relai.dll");
    if (!mod)
        mod = GetModuleHandleW(nullptr);
    if (!mod)
        return QString();
    typedef char* (*CommandFn)(const char*, const char*);
    typedef void (*FreeFn)(char*);
    static CommandFn commandFn = nullptr;
    static FreeFn freeFn = nullptr;
    static bool resolved = false;
    if (!resolved) {
        commandFn = reinterpret_cast<CommandFn>(reinterpret_cast<void*>(GetProcAddress(mod, "relaiqt_command")));
        freeFn = reinterpret_cast<FreeFn>(reinterpret_cast<void*>(GetProcAddress(mod, "relaiqt_free")));
        resolved = true;
        if (!commandFn)
            qtLog(QStringLiteral("pont Go relaiqt_command introuvable"));
    }
    if (!commandFn)
        return QString();
    const QByteArray c = cmd.toUtf8();
    const QByteArray p = payload.isEmpty() ? QByteArray("{}") : QJsonDocument(payload).toJson(QJsonDocument::Compact);
    char* r = commandFn(c.constData(), p.constData());
    QString out = r ? QString::fromUtf8(r) : QString();
    if (r && freeFn)
        freeFn(r);
    return out;
}
