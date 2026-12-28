"""Coupe les sons du client TeamSpeak 3 dans un profil de test copie.

Le profil reste local et ignore par Git. On desactive le soundpack TS3 et on
met le volume de lecture a zero pour garantir des tests E2E silencieux.
"""

import sqlite3
import sys
import time
from pathlib import Path


def main() -> int:
    if len(sys.argv) != 2:
        print("usage: mute_ts3_profile.py <settings.db>", file=sys.stderr)
        return 2
    path = Path(sys.argv[1])
    if not path.exists():
        return 0
    conn = sqlite3.connect(path)
    now = int(time.time())
    try:
        tables = {row[0] for row in conn.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        if "Notifications" in tables:
            conn.execute("DELETE FROM Notifications WHERE key='SoundPack'")
            conn.execute(
                "INSERT INTO Notifications (timestamp, key, value) VALUES (?, 'SoundPack', 'nosounds')",
                (now,),
            )
        if "Connecting" in tables:
            conn.execute("UPDATE Connecting SET value='nosounds' WHERE key='LastUsedServerSoundPack'")
        if "Profiles" in tables:
            rows = list(conn.execute("SELECT key, value FROM Profiles WHERE key LIKE 'Playback/%'"))
            for key, value in rows:
                if not isinstance(value, str):
                    continue
                lines = []
                changed = False
                for line in value.splitlines():
                    if line.startswith("VolumeModifier="):
                        lines.append("VolumeModifier=0")
                        changed = True
                    elif line.startswith("VolumeFactorWaveDb="):
                        lines.append("VolumeFactorWaveDb=-60")
                        changed = True
                    else:
                        lines.append(line)
                if changed:
                    conn.execute("UPDATE Profiles SET value=?, timestamp=? WHERE key=?", ("\n".join(lines), now, key))
        conn.commit()
    finally:
        conn.close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
