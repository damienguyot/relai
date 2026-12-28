// Shim C du plugin relai : exports TeamSpeak 3, hook de la session
// existante du client TS3 et envoi de commandes brutes sur cette session.
#include <windows.h>

#include <stdarg.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "ts3_functions.h"
#include "teamspeak/public_definitions.h"
#include "teamspeak/public_errors.h"
#include "plugin.h"
#include "ts3_compat.h"
#include "ts3parse.h"

// Fonctions exportees par le cote Go (cgo _cgo_export.h).
extern int goTs3Init(void);
extern void goTs3Shutdown(void);
extern void goTs3Log(char* line);
extern void goTs3OnPacketFrom(uintptr_t session, char* payload);
extern void goTs3OnSessionConnected(uintptr_t session, int selfId);
extern void goTs3OnSessionDisconnected(uintptr_t session);
extern void goTs3OnMenu(int id);
extern void goTs3OnTabState(int state, char* name, uintptr_t session);
extern char* goTs3QtCommand(char* cmd, char* payload);
extern void goTs3QtFree(char* ptr);
extern int goTs3IsDevMode(void);

static struct TS3Functions g_ts3;
static uintptr_t g_base = 0;
static const Ts3CompatProfile* g_compat = NULL;
static int g_recv_hooked = 0;
static int g_send_hooked = 0;
static LONG g_module_pinned = 0;
static void nlog(const char* fmt, ...);

// Le runtime Go c-shared garde des threads actifs apres ts3plugin_shutdown.
// TeamSpeak appelle FreeLibrary sur les DLL de plugins en fermant le client :
// sans epinglage, ces threads s'executent dans du code demappe et font planter
// ts3client (rapports WER "relai.dll_unloaded", 0xc0000005).
static void pin_plugin_module(void) {
    if (InterlockedCompareExchange(&g_module_pinned, 1, 0) != 0)
        return;
    HMODULE mod = NULL;
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS | GET_MODULE_HANDLE_EX_FLAG_PIN,
                            (LPCWSTR)&pin_plugin_module, &mod)) {
        InterlockedExchange(&g_module_pinned, 0);
        nlog("epinglage module relai echec err=%lu", GetLastError());
    }
}

// Plusieurs onglets TS3 peuvent etre connectes en meme temps (serveurs TS3
// 3.x et/ou TS6). Chaque connexion TS6 est identifiee par son self capture au
// paquet initserver (virtualserver_version 6.x), les paquets sont transmis a
// Go avec leur self et les commandes sont envoyees sur le self de la session.
typedef struct {
    void* self;
    char name[256];
    int major;
} RelaiConn;

typedef struct {
    uint64_t sch;
    void* self;
} SchBinding;

static SRWLOCK g_state_lock = SRWLOCK_INIT;
static RelaiConn g_conns[8];
static int g_conn_count = 0;
static SchBinding g_binds[8];
static int g_bind_count = 0;
static int g_last_tab_state = -1;
static char g_last_tab_name[256] = {0};
static uintptr_t g_last_tab_self = 0;

static void* g_recv_tramp = NULL;
static void* g_send_tramp = NULL;
static unsigned char g_recv_saved[RELAI_TS3_PATCH_MAX];
static unsigned char g_send_saved[RELAI_TS3_PATCH_MAX];

static void nlog(const char* fmt, ...) {
    char buf[1024];
    va_list ap;
    va_start(ap, fmt);
    vsnprintf(buf, sizeof(buf), fmt, ap);
    va_end(ap);
    goTs3Log(buf);
}

static const Ts3CompatProfile* find_current_compat(void) {
    if (!g_ts3.getClientLibVersion)
        return NULL;
    char* version = NULL;
    if (g_ts3.getClientLibVersion(&version) != ERROR_ok || !version)
        return NULL;
    const Ts3CompatProfile* profile = ts3_compat_find_version(version);
    if (g_ts3.freeMemory)
        g_ts3.freeMemory(version);
    return profile;
}

static void query_server_name(uint64_t sch, char* out, int cap) {
    out[0] = 0;
    if (!sch || !g_ts3.getServerVariableAsString)
        return;
    char* name = NULL;
    if (g_ts3.getServerVariableAsString(sch, VIRTUALSERVER_NAME, &name) == ERROR_ok && name) {
        snprintf(out, (size_t)cap, "%s", name);
        if (g_ts3.freeMemory)
            g_ts3.freeMemory(name);
    }
}

static void* self_for_name(const char* name) {
    void* found = NULL;
    if (!name || !name[0])
        return NULL;
    AcquireSRWLockShared(&g_state_lock);
    for (int i = 0; i < g_conn_count; ++i) {
        if (g_conns[i].major >= 6 && strcmp(g_conns[i].name, name) == 0) {
            found = g_conns[i].self;
            break;
        }
    }
    ReleaseSRWLockShared(&g_state_lock);
    return found;
}

static int conn_major(void* self) {
    int major = 0;
    AcquireSRWLockShared(&g_state_lock);
    for (int i = 0; i < g_conn_count; ++i) {
        if (g_conns[i].self == self) {
            major = g_conns[i].major;
            break;
        }
    }
    ReleaseSRWLockShared(&g_state_lock);
    return major;
}

static int register_conn(void* self, const char* name, int major) {
    int fresh = 1;
    AcquireSRWLockExclusive(&g_state_lock);
    for (int i = 0; i < g_conn_count; ++i) {
        if (g_conns[i].self == self) {
            snprintf(g_conns[i].name, sizeof(g_conns[i].name), "%s", name);
            g_conns[i].major = major;
            fresh = 0;
            break;
        }
    }
    if (fresh) {
        if (g_conn_count < 8) {
            g_conns[g_conn_count].self = self;
            snprintf(g_conns[g_conn_count].name, sizeof(g_conns[g_conn_count].name), "%s", name);
            g_conns[g_conn_count].major = major;
            g_conn_count++;
        } else {
            memmove(&g_conns[0], &g_conns[1], sizeof(g_conns[0]) * 7);
            g_conns[7].self = self;
            snprintf(g_conns[7].name, sizeof(g_conns[7].name), "%s", name);
            g_conns[7].major = major;
        }
    }
    ReleaseSRWLockExclusive(&g_state_lock);
    return fresh;
}

static void remove_conn(void* self) {
    AcquireSRWLockExclusive(&g_state_lock);
    for (int i = 0; i < g_conn_count; ++i) {
        if (g_conns[i].self == self) {
            for (int j = i; j + 1 < g_conn_count; ++j)
                g_conns[j] = g_conns[j + 1];
            g_conn_count--;
            break;
        }
    }
    ReleaseSRWLockExclusive(&g_state_lock);
}

static void bind_sch(uint64_t sch, void* self) {
    AcquireSRWLockExclusive(&g_state_lock);
    for (int i = 0; i < g_bind_count; ++i) {
        if (g_binds[i].sch == sch) {
            g_binds[i].self = self;
            ReleaseSRWLockExclusive(&g_state_lock);
            return;
        }
    }
    if (g_bind_count < 8) {
        g_binds[g_bind_count].sch = sch;
        g_binds[g_bind_count].self = self;
        g_bind_count++;
    } else {
        memmove(&g_binds[0], &g_binds[1], sizeof(g_binds[0]) * 7);
        g_binds[7].sch = sch;
        g_binds[7].self = self;
    }
    ReleaseSRWLockExclusive(&g_state_lock);
}

static void* take_bind(uint64_t sch) {
    void* self = NULL;
    AcquireSRWLockExclusive(&g_state_lock);
    for (int i = 0; i < g_bind_count; ++i) {
        if (g_binds[i].sch == sch) {
            self = g_binds[i].self;
            for (int j = i; j + 1 < g_bind_count; ++j)
                g_binds[j] = g_binds[j + 1];
            g_bind_count--;
            break;
        }
    }
    ReleaseSRWLockExclusive(&g_state_lock);
    return self;
}

// relai_poll_tab indique l'onglet TS3 actif. Etat : 0 aucun onglet connecte,
// 1 onglet actif = session TS6 connue (session = self), 2 autre serveur.
void relai_poll_tab(void) {
    if (!g_ts3.getCurrentServerConnectionHandlerID)
        return;
    uint64_t sch = g_ts3.getCurrentServerConnectionHandlerID();
    int state = 0;
    char tabname[256] = {0};
    uintptr_t session = 0;
    if (sch != 0) {
        query_server_name(sch, tabname, sizeof(tabname));
        void* self = self_for_name(tabname);
        if (self) {
            state = 1;
            session = (uintptr_t)self;
        } else {
            state = 2;
        }
    }
    if (state != g_last_tab_state || session != g_last_tab_self || strcmp(tabname, g_last_tab_name) != 0) {
        g_last_tab_state = state;
        g_last_tab_self = session;
        snprintf(g_last_tab_name, sizeof(g_last_tab_name), "%s", tabname);
        goTs3OnTabState(state, tabname, session);
    }
}

typedef void(__fastcall* RecvFn)(void*, void*, void*, void*);
typedef int(__fastcall* SendFn)(void*, void*, void*, void*, unsigned char, unsigned char);

static void* load_trampoline(void** slot) {
    return InterlockedCompareExchangePointer((PVOID volatile*)slot, NULL, NULL);
}

static void __fastcall recv_detour(void* self, void* packet, void* a3, void* a4) {
    const Ts3CompatProfile* profile = g_compat;
    if (profile && self && packet) {
        char* data = *(char**)((char*)packet + profile->packet.packet_data_offset);
        uint32_t size = *(uint32_t*)((char*)packet + profile->packet.packet_size_offset);
        if (data && (size_t)size > profile->packet.packet_prefix_len) {
            size_t n = (size_t)size - profile->packet.packet_prefix_len;
            char* tmp = (char*)malloc(n + 1);
            if (tmp) {
                memcpy(tmp, data + profile->packet.packet_prefix_len, n);
                tmp[n] = 0;
                int forward = 0;
                int major = 0;
                if (strstr(tmp, "initserver ") != NULL && ts3_parse_server_major(tmp, &major)) {
                    char name[256];
                    ts3_extract_escaped_field(tmp, "virtualserver_name=", name, sizeof(name));
                    int fresh = register_conn(self, name, major);
                    forward = (major >= 6);
                    if (fresh && major >= 6) {
                        nlog("session TS6 self=%p version=%d serveur=%s", self, major, name);
                    } else if (fresh) {
                        nlog("session non-TS6 ignoree self=%p version=%d serveur=%s", self, major, name);
                    }
                } else {
                    forward = (conn_major(self) >= 6);
                }
                if (forward)
                    goTs3OnPacketFrom((uintptr_t)self, tmp);
                free(tmp);
            }
        }
    }
    void* tramp = load_trampoline(&g_recv_tramp);
    if (tramp)
        ((RecvFn)tramp)(self, packet, a3, a4);
}

static int __fastcall send_detour(void* self, void* cmd, void* a3, void* a4, unsigned char a5, unsigned char a6) {
    void* tramp = load_trampoline(&g_send_tramp);
    if (!tramp)
        return 0;
    return ((SendFn)tramp)(self, cmd, a3, a4, a5, a6);
}

static int restore_hook_code(uintptr_t target, const unsigned char* saved, int len) {
    unsigned char* p = (unsigned char*)target;
    if (!p || !saved || len <= 0)
        return 0;
    DWORD old = 0;
    if (!VirtualProtect(p, (SIZE_T)len, PAGE_EXECUTE_READWRITE, &old))
        return 0;
    memcpy(p, saved, (size_t)len);
    FlushInstructionCache(GetCurrentProcess(), p, (SIZE_T)len);
    DWORD tmp = 0;
    return VirtualProtect(p, (SIZE_T)len, old, &tmp) != 0;
}

static int patch_function(uintptr_t target, int patch_len, void* detour, void** tramp, unsigned char* saved) {
    if (!target || !detour || !tramp || !saved || patch_len < 14)
        return 0;
    unsigned char* p = (unsigned char*)target;
    memcpy(saved, p, (size_t)patch_len);
    unsigned char* t = (unsigned char*)VirtualAlloc(NULL, 64, MEM_COMMIT | MEM_RESERVE, PAGE_EXECUTE_READWRITE);
    if (!t)
        return 0;
    memcpy(t, saved, (size_t)patch_len);
    t[patch_len + 0] = 0xFF;
    t[patch_len + 1] = 0x25;
    *(uint32_t*)(t + patch_len + 2) = 0;
    *(uint64_t*)(t + patch_len + 6) = (uint64_t)(target + (uintptr_t)patch_len);
    // Publier le trampoline avant d'ecrire le detour : un thread TS3 qui entre
    // dans le detour pendant le patch doit toujours lire un pointeur valide.
    // Le trampoline n'est jamais libere ensuite (pas de quiescence TS3).
    InterlockedExchangePointer((PVOID volatile*)tramp, t);

    DWORD old = 0;
    if (!VirtualProtect(p, (SIZE_T)patch_len, PAGE_EXECUTE_READWRITE, &old)) {
        nlog("hook protect rwx echec");
        return 0;
    }
    p[0] = 0xFF;
    p[1] = 0x25;
    *(uint32_t*)(p + 2) = 0;
    *(uint64_t*)(p + 6) = (uint64_t)detour;
    for (int i = 14; i < patch_len; ++i)
        p[i] = 0x90;
    FlushInstructionCache(GetCurrentProcess(), p, (SIZE_T)patch_len);
    DWORD tmp = 0;
    if (!VirtualProtect(p, (SIZE_T)patch_len, old, &tmp)) {
        if (restore_hook_code(target, saved, patch_len)) {
            nlog("hook protection restore echec, patch annule");
            return 0;
        }
        // Le code est reste patche et le trampoline est valide : signaler le hook
        // comme installe pour que le shutdown puisse tenter de le restaurer.
        nlog("hook protection restore echec, patch maintenu");
    }
    return 1;
}

void relai_hook_install(void) {
    if (g_recv_hooked || g_send_hooked)
        return;
    const Ts3CompatProfile* profile = find_current_compat();
    if (!profile) {
        nlog("hook desactive : version TS3 non supportee");
        return;
    }
    g_base = (uintptr_t)GetModuleHandleW(NULL);
    g_compat = profile;
    unsigned char* precv = (unsigned char*)(g_base + profile->hooks.recv_rva);
    unsigned char* psend = (unsigned char*)(g_base + profile->hooks.send_rva);
    int ok_recv = memcmp(precv, profile->hooks.recv_prologue, profile->hooks.recv_patch_len) == 0;
    int ok_send = memcmp(psend, profile->hooks.send_prologue, profile->hooks.send_patch_len) == 0;
    nlog("hook check recv=%d send=%d base=%p version=%s build=%s", ok_recv, ok_send, (void*)g_base, profile->version,
         profile->build);
    if (!ok_recv || !ok_send) {
        nlog("hook desactive : binaire TS3 non reconnu");
        g_compat = NULL;
        g_base = 0;
        return;
    }
    int a = patch_function((uintptr_t)precv, (int)profile->hooks.recv_patch_len, (void*)recv_detour, &g_recv_tramp,
                           g_recv_saved);
    if (!a) {
        nlog("hook recv echec");
        g_compat = NULL;
        g_base = 0;
        return;
    }
    g_recv_hooked = 1;
    int b = patch_function((uintptr_t)psend, (int)profile->hooks.send_patch_len, (void*)send_detour, &g_send_tramp,
                           g_send_saved);
    if (!b) {
        // Ne jamais liberer le trampoline : un thread TS3 peut encore etre
        // entre dans recv_detour. Le restaurer suffit et le pointeur reste valide.
        if (restore_hook_code((uintptr_t)precv, g_recv_saved, (int)profile->hooks.recv_patch_len)) {
            g_recv_hooked = 0;
            nlog("hook send echec, rollback recv");
        } else {
            nlog("hook send echec, rollback recv incomplet");
        }
        if (!g_recv_hooked) {
            g_compat = NULL;
            g_base = 0;
        }
        return;
    }
    g_send_hooked = 1;
    nlog("hook installed=1 recv=%p send=%p", g_recv_tramp, g_send_tramp);
}

void relai_hook_uninstall(void) {
    if (!g_recv_hooked && !g_send_hooked)
        return;
    const Ts3CompatProfile* profile = g_compat;
    if (!profile) {
        nlog("hook uninstall incomplete");
        return;
    }
    int ok = 1;
    if (g_recv_hooked) {
        if (restore_hook_code(g_base + profile->hooks.recv_rva, g_recv_saved, (int)profile->hooks.recv_patch_len))
            g_recv_hooked = 0;
        else
            ok = 0;
    }
    if (g_send_hooked) {
        if (restore_hook_code(g_base + profile->hooks.send_rva, g_send_saved, (int)profile->hooks.send_patch_len))
            g_send_hooked = 0;
        else
            ok = 0;
    }
    // Les trampolines (64 octets chacun) ne sont jamais liberes : le runtime
    // TS3 ne fournit pas de point de quiescence pour garantir qu'un thread
    // n'est plus dans un detour. Leur duree de vie est celle du processus.
    if (ok) {
        nlog("hook uninstalled");
        g_compat = NULL;
        g_base = 0;
    } else {
        nlog("hook uninstall incomplete");
    }
}

int relai_native_send_on(uintptr_t self_addr, const char* line) {
    void* self = (void*)self_addr;
    if (!self || !g_base || !g_compat || !line)
        return -1;
    const Ts3CompatPacket* pkt = &g_compat->packet;
    size_t len = strlen(line);
    char* buf = (char*)malloc(len + 1);
    if (!buf)
        return -2;
    memcpy(buf, line, len + 1);
    struct MsvcString {
        char* ptr;
        void* pad;
        uint64_t size;
        uint64_t cap;
    } s;
    s.ptr = buf;
    s.pad = NULL;
    s.size = (uint64_t)len;
    s.cap = (uint64_t)(len + 1 < 16 ? 16 : len + 1);

    typedef void*(__fastcall * AllocPacketFn)(size_t size);
    typedef void*(__fastcall * CtorPacketFn)(void* mem, void* str, unsigned short arg);
    typedef int(__fastcall * LockFn)(void* mtx);
    typedef void(__fastcall * SendPktFn)(void* handler, void* packet, void* a3);
    AllocPacketFn allocPacket = (AllocPacketFn)(g_base + pkt->alloc_rva);
    CtorPacketFn ctorPacket = (CtorPacketFn)(g_base + pkt->ctor_rva);
    LockFn lockMtx = (LockFn)(g_base + pkt->lock_rva);
    LockFn unlockMtx = (LockFn)(g_base + pkt->unlock_rva);

    void* mtx = (char*)self + pkt->self_mutex_offset;
    int lrc = lockMtx(mtx);
    if (lrc != 0) {
        free(buf);
        return -3;
    }
    void* packet = allocPacket(pkt->packet_size);
    int rc = 0;
    if (!packet) {
        rc = -4;
    } else {
        unsigned short field = *(unsigned short*)((char*)self + pkt->self_field_offset);
        ctorPacket(packet, &s, field);
        void* handler = *(void**)((char*)self + pkt->self_handler_offset);
        if (!handler) {
            rc = -5;
        } else {
            void** vt = *(void***)handler;
            SendPktFn sendPkt = (SendPktFn)vt[pkt->handler_send_vtable_offset / sizeof(void*)];
            sendPkt(handler, packet, NULL);
        }
    }
    unlockMtx(mtx);
    free(buf);
    return rc;
}

struct EnumCtx {
    DWORD pid;
    HWND best;
    LONG best_area;
};

static BOOL CALLBACK enum_main_window(HWND h, LPARAM lp) {
    struct EnumCtx* ctx = (struct EnumCtx*)lp;
    DWORD pid = 0;
    GetWindowThreadProcessId(h, &pid);
    if (pid != ctx->pid)
        return TRUE;
    if (!IsWindowVisible(h) || GetParent(h) != NULL)
        return TRUE;
    RECT r;
    if (!GetWindowRect(h, &r))
        return TRUE;
    LONG area = (r.right - r.left) * (r.bottom - r.top);
    if (area > ctx->best_area) {
        ctx->best_area = area;
        ctx->best = h;
    }
    return TRUE;
}

uintptr_t relai_find_main_window(void) {
    struct EnumCtx ctx;
    ctx.pid = GetCurrentProcessId();
    ctx.best = NULL;
    ctx.best_area = 0;
    EnumWindows(enum_main_window, (LPARAM)&ctx);
    return (uintptr_t)ctx.best;
}

int relai_module_directory(char* buf, int cap) {
    HMODULE mod = NULL;
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS | GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
                            (LPCWSTR)&relai_module_directory, &mod)) {
        return 0;
    }
    wchar_t wpath[MAX_PATH * 4];
    DWORD n = GetModuleFileNameW(mod, wpath, (DWORD)(sizeof(wpath) / sizeof(wpath[0])));
    if (n == 0 || n >= sizeof(wpath) / sizeof(wpath[0]))
        return 0;
    wchar_t* slash = wcsrchr(wpath, L'\\');
    if (slash)
        *slash = 0;
    int need = WideCharToMultiByte(CP_UTF8, 0, wpath, -1, buf, cap, NULL, NULL);
    return need > 0 && need <= cap;
}

// Version de la bibliotheque cliente TeamSpeak 3 (ex. "3.6.2 [Build: 1695203293]").
// Retourne 1 si la chaine a ete copiee dans buf, 0 si l'API TS3 est indisponible.
int relai_client_lib_version(char* buf, int cap) {
    if (!buf || cap <= 0)
        return 0;
    buf[0] = 0;
    if (!g_ts3.getClientLibVersion)
        return 0;
    char* version = NULL;
    if (g_ts3.getClientLibVersion(&version) != ERROR_ok || !version)
        return 0;
    snprintf(buf, (size_t)cap, "%s", version);
    if (g_ts3.freeMemory)
        g_ts3.freeMemory(version);
    return buf[0] != 0;
}

void relai_log_error(const char* message) {
    if (g_ts3.logMessage && message)
        g_ts3.logMessage(message, LogLevel_ERROR, "Relai", 0);
}

// Volume du pack de sons TeamSpeak ("volume_factor_wave", en dB cote SDK).
// Retourne 1 et remplit *out si la valeur est disponible, 0 sinon.
int relai_playback_wave_volume_db(float* out) {
    if (!out || !g_ts3.getCurrentServerConnectionHandlerID || !g_ts3.getPlaybackConfigValueAsFloat)
        return 0;
    uint64_t sch = g_ts3.getCurrentServerConnectionHandlerID();
    if (!sch)
        return 0;
    float db = 0.0f;
    if (g_ts3.getPlaybackConfigValueAsFloat(sch, "volume_factor_wave", &db) != ERROR_ok)
        return 0;
    *out = db;
    return 1;
}

// Pont synchrone appele par le module Qt (relai-qt.dll) pour envoyer une commande
// au routeur Go. La reponse appartient a l'appelant et se libere via
// relaiqt_free.
__declspec(dllexport) char* relaiqt_command(const char* cmd, const char* payload) {
    return goTs3QtCommand((char*)(cmd ? cmd : ""), (char*)(payload ? payload : "{}"));
}

__declspec(dllexport) void relaiqt_free(char* ptr) {
    if (ptr)
        goTs3QtFree(ptr);
}

// ---------- Exports plugin TeamSpeak 3 ----------

__declspec(dllexport) const char* ts3plugin_name(void) {
    return "Relai v1.1.0";
}
__declspec(dllexport) const char* ts3plugin_version(void) {
    return "1.1.0";
}
__declspec(dllexport) int ts3plugin_apiVersion(void) {
    return 26;
}
__declspec(dllexport) const char* ts3plugin_author(void) {
    return "Relai";
}
__declspec(dllexport) const char* ts3plugin_description(void) {
    return "Partage d'ecran TeamSpeak 6 natif via la session TeamSpeak 3.";
}
__declspec(dllexport) void ts3plugin_setFunctionPointers(const struct TS3Functions funcs) {
    pin_plugin_module();
    g_ts3 = funcs;
}
__declspec(dllexport) void ts3plugin_registerPluginID(const char* id) {
    (void)id;
}
__declspec(dllexport) void ts3plugin_freeMemory(void* data) {
    free(data);
}

__declspec(dllexport) int ts3plugin_init(void) {
    pin_plugin_module();
    int rc = goTs3Init();
    if (rc != 0)
        return rc;
    relai_hook_install();
    return 0;
}

__declspec(dllexport) void ts3plugin_shutdown(void) {
    relai_hook_uninstall();
    goTs3Shutdown();
}

__declspec(dllexport) void ts3plugin_initMenus(struct PluginMenuItem*** menuItems, char** menuIcon) {
    *menuIcon = NULL;
    const char* texts[5] = {
        "Réglages...",
        "Ouvrir le repo GitHub",
        "Vérifier les mises à jour",
        "Recharger l'interface Qt",
        "Mettre à jour et redémarrer TS3",
    };
    int count = goTs3IsDevMode() ? 5 : 3;
    struct PluginMenuItem** items = (struct PluginMenuItem**)malloc(sizeof(struct PluginMenuItem*) * (count + 1));
    for (int i = 0; i < count; ++i) {
        struct PluginMenuItem* item = (struct PluginMenuItem*)calloc(1, sizeof(struct PluginMenuItem));
        item->type = PLUGIN_MENU_TYPE_GLOBAL;
        item->id = i + 1;
        strncpy(item->text, texts[i], PLUGIN_MENU_BUFSZ - 1);
        items[i] = item;
    }
    items[count] = NULL;
    *menuItems = items;
}

__declspec(dllexport) void ts3plugin_onMenuItemEvent(uint64_t sch, enum PluginMenuType type, int menuItemID,
                                                     uint64_t selectedItemID) {
    (void)sch;
    (void)type;
    (void)selectedItemID;
    goTs3OnMenu(menuItemID);
}

__declspec(dllexport) void ts3plugin_onConnectStatusChangeEvent(uint64_t sch, int newStatus, unsigned int errorNumber) {
    (void)errorNumber;
    if (newStatus == STATUS_CONNECTION_ESTABLISHED) {
        char name[256];
        query_server_name(sch, name, sizeof(name));
        void* self = self_for_name(name);
        if (!self) {
            return;
        }
        anyID id = 0;
        if (g_ts3.getClientID && g_ts3.getClientID(sch, &id) == ERROR_ok && id != 0) {
            bind_sch(sch, self);
            nlog("connexion TS6 sch=%llu clid=%d self=%p", (unsigned long long)sch, (int)id, self);
            goTs3OnSessionConnected((uintptr_t)self, (int)id);
        }
    } else if (newStatus == STATUS_DISCONNECTED) {
        void* self = take_bind(sch);
        if (self) {
            remove_conn(self);
            nlog("deconnexion TS6 sch=%llu self=%p", (unsigned long long)sch, self);
            goTs3OnSessionDisconnected((uintptr_t)self);
        }
    }
}
