#include "ts3parse.h"

#include <stdlib.h>
#include <string.h>

int ts3_parse_server_major(const char* line, int* major) {
    if (!line || !major)
        return 0;
    const char* p = strstr(line, "virtualserver_version=");
    if (!p)
        return 0;
    p += strlen("virtualserver_version=");
    *major = atoi(p);
    return 1;
}

void ts3_extract_escaped_field(const char* line, const char* key, char* out, int cap) {
    if (!out || cap <= 0)
        return;
    out[0] = 0;
    if (!line || !key)
        return;
    const char* p = strstr(line, key);
    if (!p)
        return;
    p += strlen(key);
    int n = 0;
    while (*p && *p != ' ' && *p != '\r' && *p != '\n' && n + 1 < cap) {
        if (*p == '\\' && p[1]) {
            p++;
            switch (*p) {
            case 's':
                out[n++] = ' ';
                break;
            case 'p':
                out[n++] = '|';
                break;
            case 'n':
                out[n++] = '\n';
                break;
            case 'r':
                out[n++] = '\r';
                break;
            case 't':
                out[n++] = '\t';
                break;
            default:
                out[n++] = *p;
                break;
            }
            p++;
        } else {
            out[n++] = *p++;
        }
    }
    out[n] = 0;
}
