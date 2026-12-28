// Verifie que le module plugin reste charge apres FreeLibrary : le runtime Go
// c-shared garde des threads actifs apres ts3plugin_shutdown et TeamSpeak
// decharge la DLL a la fermeture, ce qui provoque des executions dans du code
// demappe (rapports WER relai.dll_unloaded, 0xc0000005).
#include <windows.h>

#include <stdio.h>
#include <string.h>

#include "ts3_functions.h"

static int failures = 0;

#define CHECK(cond)                                                                                                    \
    do {                                                                                                               \
        if (!(cond)) {                                                                                                 \
            printf("FAIL %s:%d: %s\n", __FILE__, __LINE__, #cond);                                                     \
            failures++;                                                                                                \
        }                                                                                                              \
    } while (0)

typedef void (*SetFunctionsFn)(const struct TS3Functions);
typedef const char* (*NameFn)(void);

static int load_proc(HMODULE mod, const char* name, void* out, size_t size) {
    FARPROC proc = GetProcAddress(mod, name);
    if (!proc || size != sizeof(proc)) {
        return 0;
    }
    memcpy(out, &proc, size);
    return 1;
}

int main(int argc, char** argv) {
    if (argc < 2) {
        printf("usage: test_plugin_pin <fixture.dll>\n");
        return 2;
    }
    const char* path = argv[1];
    HMODULE mod = LoadLibraryA(path);
    if (!mod) {
        printf("FAIL LoadLibrary %s err=%lu\n", path, GetLastError());
        return 2;
    }
    SetFunctionsFn set_functions = NULL;
    NameFn name = NULL;
    CHECK(load_proc(mod, "ts3plugin_setFunctionPointers", &set_functions, sizeof(set_functions)));
    CHECK(load_proc(mod, "ts3plugin_name", &name, sizeof(name)));
    if (!set_functions || !name) {
        FreeLibrary(mod);
        return 1;
    }
    struct TS3Functions funcs;
    memset(&funcs, 0, sizeof(funcs));
    set_functions(funcs);
    set_functions(funcs);
    CHECK(strcmp(name(), "Relai v1.1.0") == 0);

    BOOL freed = FreeLibrary(mod);
    CHECK(freed);
    HMODULE remaining = GetModuleHandleA(path);
    CHECK(remaining != NULL);

    if (remaining) {
        NameFn name_after = NULL;
        CHECK(load_proc(remaining, "ts3plugin_name", &name_after, sizeof(name_after)));
        if (name_after) {
            CHECK(strcmp(name_after(), "Relai v1.1.0") == 0);
        }
    }
    if (failures == 0) {
        printf("PASS plugin pinned apres FreeLibrary\n");
    }
    return failures == 0 ? 0 : 1;
}
