#include "ts3parse.h"

#include <stdio.h>
#include <string.h>

static int failures = 0;

#define CHECK(cond)                                                          \
    do {                                                                     \
        if (!(cond)) {                                                       \
            printf("FAIL %s:%d: %s\n", __FILE__, __LINE__, #cond);           \
            failures++;                                                      \
        }                                                                    \
    } while (0)

static void expect_str(const char* got, const char* want) {
    if (strcmp(got, want) != 0) {
        printf("FAIL chaine: got=\"%s\" want=\"%s\"\n", got, want);
        failures++;
    }
}

static void test_parse_server_major(void) {
    int major = 42;
    CHECK(ts3_parse_server_major(NULL, &major) == 0);
    CHECK(major == 42);
    CHECK(ts3_parse_server_major("initserver virtualserver_version=6 ok", NULL) == 0);
    CHECK(ts3_parse_server_major("initserver virtualserver_id=1", &major) == 0);
    CHECK(major == 42);
    CHECK(ts3_parse_server_major("initserver virtualserver_version=6", &major) == 1);
    CHECK(major == 6);
    CHECK(ts3_parse_server_major("virtualserver_version=3", &major) == 1);
    CHECK(major == 3);
    CHECK(ts3_parse_server_major("a virtualserver_version= 7", &major) == 1);
    CHECK(major == 7);
    CHECK(ts3_parse_server_major("virtualserver_version=abc", &major) == 1);
    CHECK(major == 0);
    CHECK(ts3_parse_server_major("virtualserver_version=3.13.8", &major) == 1);
    CHECK(major == 3);
    CHECK(ts3_parse_server_major("virtualserver_version=", &major) == 1);
    CHECK(major == 0);
}

static void test_extract_basic(void) {
    char out[64];
    memset(out, 'x', sizeof(out));
    ts3_extract_escaped_field(NULL, "k=", out, (int)sizeof(out));
    expect_str(out, "");
    ts3_extract_escaped_field("k=val", NULL, out, (int)sizeof(out));
    expect_str(out, "");
    memset(out, 'x', sizeof(out));
    ts3_extract_escaped_field("k=val", "k=", NULL, 10);
    ts3_extract_escaped_field("k=val", "k=", out, 0);
    CHECK(out[0] == 'x');
    ts3_extract_escaped_field("k=val", "k=", out, -4);
    CHECK(out[0] == 'x');

    memset(out, 'x', sizeof(out));
    ts3_extract_escaped_field("autre=1", "k=", out, (int)sizeof(out));
    expect_str(out, "");
    ts3_extract_escaped_field("k=val reste", "k=", out, (int)sizeof(out));
    expect_str(out, "val");
    ts3_extract_escaped_field("k=val\rreste", "k=", out, (int)sizeof(out));
    expect_str(out, "val");
    ts3_extract_escaped_field("k=val\nreste", "k=", out, (int)sizeof(out));
    expect_str(out, "val");
    ts3_extract_escaped_field("k= next=1", "k=", out, (int)sizeof(out));
    expect_str(out, "");
    ts3_extract_escaped_field("k=a=b=c fin", "k=", out, (int)sizeof(out));
    expect_str(out, "a=b=c");
    ts3_extract_escaped_field("prefix=k=v", "k=", out, (int)sizeof(out));
    expect_str(out, "v");
}

static void test_extract_escapes(void) {
    char out[64];
    ts3_extract_escaped_field("k=a\\sb\\pc\\nd\\re\\tf", "k=", out, (int)sizeof(out));
    expect_str(out, "a b|c\nd\re\tf");
    ts3_extract_escaped_field("k=\\x\\q\\s", "k=", out, (int)sizeof(out));
    expect_str(out, "xq ");
    ts3_extract_escaped_field("k=a\\\\b", "k=", out, (int)sizeof(out));
    expect_str(out, "a\\b");
    ts3_extract_escaped_field("k=fin\\", "k=", out, (int)sizeof(out));
    expect_str(out, "fin\\");
    ts3_extract_escaped_field("k=un\\sdeux\\p", "k=", out, (int)sizeof(out));
    expect_str(out, "un deux|");
}

static void test_extract_truncation(void) {
    char out[8];
    memset(out, 'x', sizeof(out));
    ts3_extract_escaped_field("k=abcdef", "k=", out, 4);
    expect_str(out, "abc");
    CHECK(out[4] == 'x');
    memset(out, 'x', sizeof(out));
    ts3_extract_escaped_field("k=abcdef", "k=", out, 1);
    expect_str(out, "");
    CHECK(out[1] == 'x');
    ts3_extract_escaped_field("k=\\s\\s\\s", "k=", out, 2);
    expect_str(out, " ");
    ts3_extract_escaped_field("k=ab\\scd", "k=", out, 4);
    expect_str(out, "ab ");
}

int main(void) {
    test_parse_server_major();
    test_extract_basic();
    test_extract_escapes();
    test_extract_truncation();
    if (failures) {
        printf("RESULT failures=%d\n", failures);
        return 1;
    }
    printf("RESULT failures=0\n");
    return 0;
}
