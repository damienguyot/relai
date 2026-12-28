#include "stream_tab_label.h"

#include "i18n.h"

QString streamTabLabel(const QString& version, const QString& updateVersion, bool showUpdateAlert) {
    if (version.isEmpty())
        return trText("Stream");
    QString label = trText("Stream") + QStringLiteral(" (Relai v") + version;
    if (showUpdateAlert && !updateVersion.isEmpty())
        label += QStringLiteral(" - ") + trText("Mise à jour disponible sur GitHub") + QStringLiteral(" (v") +
                 updateVersion + QStringLiteral("))");
    else
        label += QStringLiteral(")");
    return label;
}
