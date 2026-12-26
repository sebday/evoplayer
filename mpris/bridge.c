#define _GNU_SOURCE
#include <ctype.h>
#include <dbus/dbus.h>
#include <errno.h>
#include <fcntl.h>
#include <math.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <sys/un.h>
#include <time.h>
#include <unistd.h>

#define BUS_NAME "org.mpris.MediaPlayer2.evoplayer"
#define OBJ_PATH "/org/mpris/MediaPlayer2"
#define MAX_IPC_BYTES (4 * 1024 * 1024)
#define MAX_TIME_SEC 1.0e12

static char socket_path[512];
static char last_state[64];
static char last_title[512];
static char last_artist[512];
static char last_album[512];
static char last_path[1024];
static char last_art[1024];
static int last_volume = -1;
static int last_shuffle = -1;
static int last_repeat = -1;

static uint64_t monotonic_ms(void) {
    struct timespec ts;
    if (clock_gettime(CLOCK_MONOTONIC, &ts) != 0) return 0;
    return (uint64_t)ts.tv_sec * 1000u + (uint64_t)(ts.tv_nsec / 1000000L);
}

static double clamp_double(double v, double lo, double hi) {
    if (!isfinite(v)) return 0.0;
    if (v < lo) return lo;
    if (v > hi) return hi;
    return v;
}

static dbus_int64_t seconds_to_us(double sec) {
    if (!isfinite(sec) || sec <= 0.0) return 0;
    if (sec > MAX_TIME_SEC) sec = MAX_TIME_SEC;
    return (dbus_int64_t)(sec * 1000000.0);
}

static int ipc_call_dyn(const char *method, const char *params, char **out_buf) {
    *out_buf = NULL;
    struct sockaddr_un addr;
    size_t slen = strlen(socket_path);
    if (slen == 0 || slen >= sizeof(addr.sun_path)) return -1;

    int fd = socket(AF_UNIX, SOCK_STREAM, 0);
    if (fd < 0) return -1;
    struct timeval tv = { .tv_sec = 2, .tv_usec = 0 };
    setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof(tv));
    setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof(tv));
    memset(&addr, 0, sizeof(addr));
    addr.sun_family = AF_UNIX;
    memcpy(addr.sun_path, socket_path, slen + 1);
    while (connect(fd, (struct sockaddr *)&addr, sizeof(addr)) < 0) {
        if (errno == EINTR) continue;
        if (errno == EISCONN) break;
        close(fd);
        return -1;
    }
    char req[1024];
    int req_len = snprintf(req, sizeof(req), "{\"id\":1,\"method\":\"%s\",\"params\":%s}\n", method, params ? params : "null");
    if (req_len < 0 || (size_t)req_len >= sizeof(req)) {
        close(fd);
        return -1;
    }
    size_t sent = 0;
    while (sent < (size_t)req_len) {
        ssize_t w = send(fd, req + sent, (size_t)req_len - sent, MSG_NOSIGNAL);
        if (w < 0) {
            if (errno == EINTR) continue;
            close(fd);
            return -1;
        }
        if (w == 0) {
            close(fd);
            return -1;
        }
        sent += (size_t)w;
    }
    size_t cap = 16384;
    size_t n = 0;
    char *buf = malloc(cap);
    if (!buf) {
        close(fd);
        return -1;
    }
    for (;;) {
        if (n + 4096 >= cap) {
            if (cap >= MAX_IPC_BYTES) break;
            size_t next_cap = cap * 2;
            if (next_cap > MAX_IPC_BYTES) next_cap = MAX_IPC_BYTES;
            char *grown = realloc(buf, next_cap);
            if (!grown) {
                free(buf);
                close(fd);
                return -1;
            }
            buf = grown;
            cap = next_cap;
        }
        ssize_t got = read(fd, buf + n, cap - n - 1);
        if (got < 0) {
            if (errno == EINTR) continue;
            break;
        }
        if (got == 0) break;
        size_t prev_n = n;
        n += (size_t)got;
        char *nl = memchr(buf + prev_n, '\n', (size_t)got);
        if (nl) {
            *nl = 0;
            close(fd);
            *out_buf = buf;
            return 0;
        }
    }
    free(buf);
    close(fd);
    return -1;
}

static const char *skip_ws(const char *p) {
    while (p && (*p == ' ' || *p == '\t' || *p == '\r' || *p == '\n')) p++;
    return p;
}

static const char *skip_json_value(const char *p);

static const char *skip_json_string(const char *p) {
    if (!p || *p != '"') return p;
    p++;
    while (*p && *p != '"') {
        if (*p == '\\' && p[1]) p += 2;
        else p++;
    }
    return *p == '"' ? p + 1 : p;
}

static const char *skip_json_value(const char *p) {
    p = skip_ws(p);
    if (!p || !*p) return p;
    if (*p == '"') return skip_json_string(p);
    if (*p == '{' || *p == '[') {
        int depth = 1;
        p++;
        while (*p && depth > 0) {
            if (*p == '"') p = skip_json_string(p);
            else {
                if (*p == '{' || *p == '[') depth++;
                else if (*p == '}' || *p == ']') depth--;
                p++;
            }
        }
        return p;
    }
    while (*p && *p != ',' && *p != '}' && *p != ']' && !isspace((unsigned char)*p)) p++;
    return p;
}

/* Finds a direct key inside a JSON object starting at `obj` (pointing at '{'). */
static const char *json_obj_find(const char *obj, const char *key) {
    if (!obj) return NULL;
    const char *p = skip_ws(obj);
    if (*p != '{') return NULL;
    p = skip_ws(p + 1);
    size_t klen = strlen(key);
    while (*p && *p != '}') {
        if (*p != '"') return NULL;
        const char *kstart = p + 1;
        const char *kend = skip_json_string(p);
        if (kend <= kstart) return NULL;
        size_t len = (size_t)(kend - kstart - 1);
        p = skip_ws(kend);
        if (*p != ':') return NULL;
        p = skip_ws(p + 1);
        if (len == klen && memcmp(kstart, key, klen) == 0) {
            return p;
        }
        p = skip_ws(skip_json_value(p));
        if (*p == ',') p = skip_ws(p + 1);
    }
    return NULL;
}

static int hex_val(char c) {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
}

static size_t append_utf8(char *out, size_t i, size_t out_len, unsigned int cp) {
    if (cp == 0u || (cp >= 0xD800u && cp <= 0xDFFFu) || cp > 0x10FFFFu) {
        cp = 0xFFFDu;
    }
    if (cp < 0x80u) {
        if (i + 1 < out_len) out[i++] = (char)cp;
    } else if (cp < 0x800u) {
        if (i + 2 < out_len) {
            out[i++] = (char)(0xC0u | (cp >> 6));
            out[i++] = (char)(0x80u | (cp & 0x3Fu));
        }
    } else if (cp < 0x10000u) {
        if (i + 3 < out_len) {
            out[i++] = (char)(0xE0u | (cp >> 12));
            out[i++] = (char)(0x80u | ((cp >> 6) & 0x3Fu));
            out[i++] = (char)(0x80u | (cp & 0x3Fu));
        }
    } else {
        if (i + 4 < out_len) {
            out[i++] = (char)(0xF0u | (cp >> 18));
            out[i++] = (char)(0x80u | ((cp >> 12) & 0x3Fu));
            out[i++] = (char)(0x80u | ((cp >> 6) & 0x3Fu));
            out[i++] = (char)(0x80u | (cp & 0x3Fu));
        }
    }
    return i;
}

static int parse_hex4(const char *p, unsigned int *out_cp) {
    int h0 = hex_val(p[0]);
    int h1 = (h0 >= 0) ? hex_val(p[1]) : -1;
    int h2 = (h1 >= 0) ? hex_val(p[2]) : -1;
    int h3 = (h2 >= 0) ? hex_val(p[3]) : -1;
    if (h3 < 0) return 0;
    *out_cp = (unsigned int)((h0 << 12) | (h1 << 8) | (h2 << 4) | h3);
    return 1;
}

static void sanitize_utf8_buf(const char *src, char *dst, size_t dst_len) {
    if (dst_len == 0) return;
    if (!src) {
        dst[0] = 0;
        return;
    }
    const unsigned char *p = (const unsigned char *)src;
    size_t i = 0;
    while (*p && i + 1 < dst_len) {
        unsigned char c = *p;
        if (c < 0x80u) {
            dst[i++] = (char)c;
            p++;
            continue;
        }
        unsigned int cp = 0;
        size_t len = 0;
        if ((c & 0xE0u) == 0xC0u && (p[1] & 0xC0u) == 0x80u) {
            cp = ((unsigned int)(c & 0x1Fu) << 6) | (unsigned int)(p[1] & 0x3Fu);
            if (cp >= 0x80u) len = 2;
        } else if ((c & 0xF0u) == 0xE0u && (p[1] & 0xC0u) == 0x80u && (p[2] & 0xC0u) == 0x80u) {
            cp = ((unsigned int)(c & 0x0Fu) << 12) | ((unsigned int)(p[1] & 0x3Fu) << 6) | (unsigned int)(p[2] & 0x3Fu);
            if (cp >= 0x800u && !(cp >= 0xD800u && cp <= 0xDFFFu)) len = 3;
        } else if ((c & 0xF8u) == 0xF0u && (p[1] & 0xC0u) == 0x80u && (p[2] & 0xC0u) == 0x80u && (p[3] & 0xC0u) == 0x80u) {
            cp = ((unsigned int)(c & 0x07u) << 18) | ((unsigned int)(p[1] & 0x3Fu) << 12) |
                 ((unsigned int)(p[2] & 0x3Fu) << 6) | (unsigned int)(p[3] & 0x3Fu);
            if (cp >= 0x10000u && cp <= 0x10FFFFu) len = 4;
        }
        if (len > 0) {
            if (i + len >= dst_len) break;
            memcpy(dst + i, p, len);
            i += len;
            p += len;
        } else {
            size_t next_i = append_utf8(dst, i, dst_len, 0xFFFDu);
            if (next_i == i) break;
            i = next_i;
            p++;
        }
    }
    dst[i] = 0;
}

static size_t trim_incomplete_utf8(const char *s, size_t len) {
    if (len == 0) return 0;
    size_t back = 0;
    while (back < len && back < 4 && (((unsigned char)s[len - 1 - back]) & 0xC0u) == 0x80u) {
        back++;
    }
    if (back == len) return 0;
    unsigned char lead = (unsigned char)s[len - 1 - back];
    size_t need = 1;
    if ((lead & 0x80u) == 0) need = 1;
    else if ((lead & 0xE0u) == 0xC0u) need = 2;
    else if ((lead & 0xF0u) == 0xE0u) need = 3;
    else if ((lead & 0xF8u) == 0xF0u) need = 4;
    else return len - 1 - back;
    if (back + 1 < need) return len - 1 - back;
    return len;
}

static void json_str_field(const char *data_obj, const char *key, char *out, size_t out_len) {
    if (out_len == 0) return;
    out[0] = 0;
    const char *at = json_obj_find(data_obj, key);
    if (!at || *at != '"') return;
    at++;
    size_t i = 0;
    while (*at && *at != '"' && i + 1 < out_len) {
        if (*at == '\\' && at[1]) {
            at++;
            switch (*at) {
                case '"': out[i++] = '"'; at++; break;
                case '\\': out[i++] = '\\'; at++; break;
                case '/': out[i++] = '/'; at++; break;
                case 'b': out[i++] = '\b'; at++; break;
                case 'f': out[i++] = '\f'; at++; break;
                case 'n': out[i++] = '\n'; at++; break;
                case 'r': out[i++] = '\r'; at++; break;
                case 't': out[i++] = '\t'; at++; break;
                case 'u': {
                    unsigned int cp = 0;
                    if (parse_hex4(at + 1, &cp)) {
                        at += 5;
                        if (cp >= 0xD800u && cp <= 0xDBFFu && at[0] == '\\' && at[1] == 'u') {
                            unsigned int low = 0;
                            if (parse_hex4(at + 2, &low) && low >= 0xDC00u && low <= 0xDFFFu) {
                                cp = 0x10000u + (((cp - 0xD800u) << 10) | (low - 0xDC00u));
                                at += 6;
                            }
                        }
                        if (cp == 0u) {
                            /* Reject \u0000: libdbus forbids embedded NULs in strings. */
                            break;
                        }
                        size_t next_i = append_utf8(out, i, out_len, cp);
                        if (next_i == i) goto done;
                        i = next_i;
                    } else {
                        at++;
                    }
                    break;
                }
                default: out[i++] = *at++; break;
            }
        } else {
            out[i++] = *at++;
        }
    }
done:
    i = trim_incomplete_utf8(out, i);
    out[i] = 0;
    if (!dbus_validate_utf8(out, NULL)) {
        char clean[2048];
        size_t cap = out_len < sizeof(clean) ? out_len : sizeof(clean);
        sanitize_utf8_buf(out, clean, cap);
        snprintf(out, out_len, "%s", clean);
    }
}

static double json_num_field(const char *data_obj, const char *key) {
    const char *at = json_obj_find(data_obj, key);
    if (!at) return 0.0;
    return strtod(at, NULL);
}

static int json_bool_field(const char *data_obj, const char *key) {
    const char *at = json_obj_find(data_obj, key);
    if (!at) return 0;
    return strncmp(at, "true", 4) == 0;
}

static const char *load_state(char **raw_out) {
    *raw_out = NULL;
    if (ipc_call_dyn("state.get", "null", raw_out) == 0 && *raw_out) {
        const char *data = json_obj_find(*raw_out, "data");
        if (data && *data == '{') return data;
    }
    return "{\"state\":\"stopped\"}";
}

static const char *playback_status(const char *state) {
    if (strcmp(state, "playing") == 0) return "Playing";
    if (strcmp(state, "paused") == 0) return "Paused";
    return "Stopped";
}

static void append_safe_dbus_str(DBusMessageIter *iter, const char *value) {
    char clean[2048];
    const char *safe = value ? value : "";
    if (!dbus_validate_utf8(safe, NULL)) {
        sanitize_utf8_buf(safe, clean, sizeof(clean));
        safe = clean;
    }
    dbus_message_iter_append_basic(iter, DBUS_TYPE_STRING, &safe);
}

static void append_variant_str(DBusMessageIter *iter, const char *value) {
    DBusMessageIter variant;
    dbus_message_iter_open_container(iter, DBUS_TYPE_VARIANT, "s", &variant);
    append_safe_dbus_str(&variant, value);
    dbus_message_iter_close_container(iter, &variant);
}

static void append_variant_bool(DBusMessageIter *iter, dbus_bool_t value) {
    DBusMessageIter variant;
    dbus_message_iter_open_container(iter, DBUS_TYPE_VARIANT, "b", &variant);
    dbus_message_iter_append_basic(&variant, DBUS_TYPE_BOOLEAN, &value);
    dbus_message_iter_close_container(iter, &variant);
}

static void append_variant_double(DBusMessageIter *iter, double value) {
    DBusMessageIter variant;
    if (!isfinite(value)) value = 0.0;
    dbus_message_iter_open_container(iter, DBUS_TYPE_VARIANT, "d", &variant);
    dbus_message_iter_append_basic(&variant, DBUS_TYPE_DOUBLE, &value);
    dbus_message_iter_close_container(iter, &variant);
}

static void append_variant_i64(DBusMessageIter *iter, dbus_int64_t value) {
    DBusMessageIter variant;
    dbus_message_iter_open_container(iter, DBUS_TYPE_VARIANT, "x", &variant);
    dbus_message_iter_append_basic(&variant, DBUS_TYPE_INT64, &value);
    dbus_message_iter_close_container(iter, &variant);
}

static void append_dict_str(DBusMessageIter *dict, const char *key, const char *value) {
    DBusMessageIter entry;
    dbus_message_iter_open_container(dict, DBUS_TYPE_DICT_ENTRY, NULL, &entry);
    dbus_message_iter_append_basic(&entry, DBUS_TYPE_STRING, &key);
    append_variant_str(&entry, value);
    dbus_message_iter_close_container(dict, &entry);
}

static void append_dict_bool(DBusMessageIter *dict, const char *key, dbus_bool_t value) {
    DBusMessageIter entry;
    dbus_message_iter_open_container(dict, DBUS_TYPE_DICT_ENTRY, NULL, &entry);
    dbus_message_iter_append_basic(&entry, DBUS_TYPE_STRING, &key);
    append_variant_bool(&entry, value);
    dbus_message_iter_close_container(dict, &entry);
}

static void append_dict_double(DBusMessageIter *dict, const char *key, double value) {
    DBusMessageIter entry;
    dbus_message_iter_open_container(dict, DBUS_TYPE_DICT_ENTRY, NULL, &entry);
    dbus_message_iter_append_basic(&entry, DBUS_TYPE_STRING, &key);
    append_variant_double(&entry, value);
    dbus_message_iter_close_container(dict, &entry);
}

static void append_dict_i64_us(DBusMessageIter *dict, const char *key, dbus_int64_t value) {
    DBusMessageIter entry;
    dbus_message_iter_open_container(dict, DBUS_TYPE_DICT_ENTRY, NULL, &entry);
    dbus_message_iter_append_basic(&entry, DBUS_TYPE_STRING, &key);
    append_variant_i64(&entry, value);
    dbus_message_iter_close_container(dict, &entry);
}

static void encode_file_url(const char *path, char *out, size_t out_len) {
    size_t i = 0;
    const char *prefix = "file://";
    while (*prefix && i + 1 < out_len) out[i++] = *prefix++;
    for (const unsigned char *p = (const unsigned char *)path; *p && i + 1 < out_len; p++) {
        unsigned char c = *p;
        if (isalnum(c) || c == '/' || c == '-' || c == '_' || c == '.' || c == '~') {
            out[i++] = (char)c;
        } else if (i + 3 < out_len) {
            static const char hex[] = "0123456789ABCDEF";
            out[i++] = '%';
            out[i++] = hex[c >> 4];
            out[i++] = hex[c & 0xF];
        } else {
            break;
        }
    }
    out[i] = 0;
}

static void append_metadata(DBusMessageIter *iter, const char *data) {
    char title[512], artist[512], album[512], path[1024], art[1024];
    json_str_field(data, "title", title, sizeof(title));
    json_str_field(data, "artist", artist, sizeof(artist));
    json_str_field(data, "album", album, sizeof(album));
    json_str_field(data, "path", path, sizeof(path));
    json_str_field(data, "art", art, sizeof(art));
    double duration = json_num_field(data, "duration");
    DBusMessageIter variant, dict;
    dbus_message_iter_open_container(iter, DBUS_TYPE_VARIANT, "a{sv}", &variant);
    dbus_message_iter_open_container(&variant, DBUS_TYPE_ARRAY, "{sv}", &dict);
    const char *trackid_key = "mpris:trackid";
    DBusMessageIter entry, track_var;
    dbus_message_iter_open_container(&dict, DBUS_TYPE_DICT_ENTRY, NULL, &entry);
    dbus_message_iter_append_basic(&entry, DBUS_TYPE_STRING, &trackid_key);
    dbus_message_iter_open_container(&entry, DBUS_TYPE_VARIANT, "o", &track_var);
    const char *trackid = "/org/evoplayer/CurrentTrack";
    dbus_message_iter_append_basic(&track_var, DBUS_TYPE_OBJECT_PATH, &trackid);
    dbus_message_iter_close_container(&entry, &track_var);
    dbus_message_iter_close_container(&dict, &entry);
    if (title[0]) append_dict_str(&dict, "xesam:title", title);
    if (artist[0]) {
        const char *artist_key = "xesam:artist";
        DBusMessageIter a_entry, a_var, a_arr;
        dbus_message_iter_open_container(&dict, DBUS_TYPE_DICT_ENTRY, NULL, &a_entry);
        dbus_message_iter_append_basic(&a_entry, DBUS_TYPE_STRING, &artist_key);
        dbus_message_iter_open_container(&a_entry, DBUS_TYPE_VARIANT, "as", &a_var);
        dbus_message_iter_open_container(&a_var, DBUS_TYPE_ARRAY, "s", &a_arr);
        append_safe_dbus_str(&a_arr, artist);
        dbus_message_iter_close_container(&a_var, &a_arr);
        dbus_message_iter_close_container(&a_entry, &a_var);
        dbus_message_iter_close_container(&dict, &a_entry);
    }
    if (album[0]) append_dict_str(&dict, "xesam:album", album);
    if (path[0]) {
        char url[2048];
        if (strncmp(path, "http://", 7) == 0 || strncmp(path, "https://", 8) == 0 || strncmp(path, "file://", 7) == 0)
            snprintf(url, sizeof(url), "%s", path);
        else
            encode_file_url(path, url, sizeof(url));
        append_dict_str(&dict, "xesam:url", url);
    }
    if (art[0]) {
        char url[2048];
        if (strncmp(art, "file://", 7) == 0 || strncmp(art, "http://", 7) == 0 || strncmp(art, "https://", 8) == 0)
            snprintf(url, sizeof(url), "%s", art);
        else
            encode_file_url(art, url, sizeof(url));
        append_dict_str(&dict, "mpris:artUrl", url);
    }
    if (isfinite(duration) && duration > 0.0) {
        const char *len_key = "mpris:length";
        DBusMessageIter l_entry;
        dbus_message_iter_open_container(&dict, DBUS_TYPE_DICT_ENTRY, NULL, &l_entry);
        dbus_message_iter_append_basic(&l_entry, DBUS_TYPE_STRING, &len_key);
        append_variant_i64(&l_entry, seconds_to_us(duration));
        dbus_message_iter_close_container(&dict, &l_entry);
    }
    dbus_message_iter_close_container(&variant, &dict);
    dbus_message_iter_close_container(iter, &variant);
}

static void append_player_props(DBusMessageIter *dict, const char *data) {
    char state[64];
    json_str_field(data, "state", state, sizeof(state));
    append_dict_str(dict, "PlaybackStatus", playback_status(state));
    append_dict_str(dict, "LoopStatus", json_bool_field(data, "repeat") ? "Track" : "None");
    append_dict_double(dict, "Rate", 1.0);
    append_dict_bool(dict, "Shuffle", json_bool_field(data, "shuffle"));
    DBusMessageIter entry;
    const char *meta_key = "Metadata";
    dbus_message_iter_open_container(dict, DBUS_TYPE_DICT_ENTRY, NULL, &entry);
    dbus_message_iter_append_basic(&entry, DBUS_TYPE_STRING, &meta_key);
    append_metadata(&entry, data);
    dbus_message_iter_close_container(dict, &entry);
    double vol = clamp_double(json_num_field(data, "volume"), 0.0, 100.0);
    append_dict_double(dict, "Volume", vol / 100.0);
    append_dict_i64_us(dict, "Position", seconds_to_us(json_num_field(data, "position")));
    append_dict_double(dict, "MinimumRate", 1.0);
    append_dict_double(dict, "MaximumRate", 1.0);
    append_dict_bool(dict, "CanGoNext", 1);
    append_dict_bool(dict, "CanGoPrevious", 1);
    append_dict_bool(dict, "CanPlay", 1);
    append_dict_bool(dict, "CanPause", 1);
    append_dict_bool(dict, "CanSeek", 1);
    append_dict_bool(dict, "CanControl", 1);
}

static void append_root_props(DBusMessageIter *dict) {
    append_dict_bool(dict, "CanQuit", 0);
    append_dict_bool(dict, "CanRaise", 0);
    append_dict_bool(dict, "HasTrackList", 0);
    append_dict_str(dict, "Identity", "evoplayer");
    append_dict_str(dict, "DesktopEntry", "evoplayer");
}

static int append_single_prop(DBusMessageIter *iter, const char *iface, const char *prop, const char *data) {
    if (strcmp(iface, "org.mpris.MediaPlayer2") == 0) {
        if (strcmp(prop, "CanQuit") == 0) { append_variant_bool(iter, 0); return 1; }
        if (strcmp(prop, "CanRaise") == 0) { append_variant_bool(iter, 0); return 1; }
        if (strcmp(prop, "HasTrackList") == 0) { append_variant_bool(iter, 0); return 1; }
        if (strcmp(prop, "Identity") == 0) { append_variant_str(iter, "evoplayer"); return 1; }
        if (strcmp(prop, "DesktopEntry") == 0) { append_variant_str(iter, "evoplayer"); return 1; }
        return 0;
    }
    if (strcmp(iface, "org.mpris.MediaPlayer2.Player") == 0) {
        if (strcmp(prop, "PlaybackStatus") == 0) {
            char state[64];
            json_str_field(data, "state", state, sizeof(state));
            append_variant_str(iter, playback_status(state));
            return 1;
        }
        if (strcmp(prop, "LoopStatus") == 0) {
            append_variant_str(iter, json_bool_field(data, "repeat") ? "Track" : "None");
            return 1;
        }
        if (strcmp(prop, "Rate") == 0 || strcmp(prop, "MinimumRate") == 0 || strcmp(prop, "MaximumRate") == 0) {
            append_variant_double(iter, 1.0);
            return 1;
        }
        if (strcmp(prop, "Shuffle") == 0) {
            append_variant_bool(iter, json_bool_field(data, "shuffle"));
            return 1;
        }
        if (strcmp(prop, "Metadata") == 0) {
            append_metadata(iter, data);
            return 1;
        }
        if (strcmp(prop, "Volume") == 0) {
            double vol = clamp_double(json_num_field(data, "volume"), 0.0, 100.0);
            append_variant_double(iter, vol / 100.0);
            return 1;
        }
        if (strcmp(prop, "Position") == 0) {
            append_variant_i64(iter, seconds_to_us(json_num_field(data, "position")));
            return 1;
        }
        if (strcmp(prop, "CanGoNext") == 0 || strcmp(prop, "CanGoPrevious") == 0 ||
            strcmp(prop, "CanPlay") == 0 || strcmp(prop, "CanPause") == 0 ||
            strcmp(prop, "CanSeek") == 0 || strcmp(prop, "CanControl") == 0) {
            append_variant_bool(iter, 1);
            return 1;
        }
        return 0;
    }
    return 0;
}

static void send_empty_reply(DBusConnection *conn, DBusMessage *msg) {
    DBusMessage *reply = dbus_message_new_method_return(msg);
    if (reply) {
        dbus_connection_send(conn, reply, NULL);
        dbus_message_unref(reply);
    }
}

static void send_error_reply(DBusConnection *conn, DBusMessage *msg, const char *err_name, const char *err_msg) {
    DBusMessage *reply = dbus_message_new_error(msg, err_name, err_msg);
    if (reply) {
        dbus_connection_send(conn, reply, NULL);
        dbus_message_unref(reply);
    }
}

static DBusHandlerResult handle_msg(DBusConnection *conn, DBusMessage *msg, void *user) {
    (void)user;
    if (dbus_message_is_method_call(msg, "org.freedesktop.DBus.Introspectable", "Introspect")) {
        DBusMessage *reply = dbus_message_new_method_return(msg);
        if (!reply) return DBUS_HANDLER_RESULT_HANDLED;
        const char *xml =
            "<!DOCTYPE node PUBLIC \"-//freedesktop//DTD D-BUS Object Introspection 1.0//EN\" "
            "\"http://www.freedesktop.org/standards/dbus/1.0/introspect.dtd\">"
            "<node><interface name=\"org.mpris.MediaPlayer2\">"
            "<method name=\"Raise\"/><method name=\"Quit\"/>"
            "<property name=\"Identity\" type=\"s\" access=\"read\"/>"
            "<property name=\"DesktopEntry\" type=\"s\" access=\"read\"/>"
            "<property name=\"CanQuit\" type=\"b\" access=\"read\"/>"
            "<property name=\"CanRaise\" type=\"b\" access=\"read\"/>"
            "<property name=\"HasTrackList\" type=\"b\" access=\"read\"/>"
            "</interface><interface name=\"org.mpris.MediaPlayer2.Player\">"
            "<method name=\"PlayPause\"/><method name=\"Play\"/><method name=\"Pause\"/>"
            "<method name=\"Stop\"/><method name=\"Next\"/><method name=\"Previous\"/>"
            "<method name=\"Seek\"><arg direction=\"in\" type=\"x\"/></method>"
            "<method name=\"SetPosition\"><arg direction=\"in\" type=\"o\"/><arg direction=\"in\" type=\"x\"/></method>"
            "<property name=\"PlaybackStatus\" type=\"s\" access=\"read\"/>"
            "<property name=\"LoopStatus\" type=\"s\" access=\"readwrite\"/>"
            "<property name=\"Rate\" type=\"d\" access=\"read\"/>"
            "<property name=\"Shuffle\" type=\"b\" access=\"readwrite\"/>"
            "<property name=\"Metadata\" type=\"a{sv}\" access=\"read\"/>"
            "<property name=\"Volume\" type=\"d\" access=\"readwrite\"/>"
            "<property name=\"Position\" type=\"x\" access=\"read\"/>"
            "</interface></node>";
        dbus_message_append_args(reply, DBUS_TYPE_STRING, &xml, DBUS_TYPE_INVALID);
        dbus_connection_send(conn, reply, NULL);
        dbus_message_unref(reply);
        return DBUS_HANDLER_RESULT_HANDLED;
    }

    char *raw = NULL;
    if (dbus_message_is_method_call(msg, "org.mpris.MediaPlayer2.Player", "PlayPause")) {
        ipc_call_dyn("playback.toggle", "null", &raw);
        free(raw);
        send_empty_reply(conn, msg);
        return DBUS_HANDLER_RESULT_HANDLED;
    }
    if (dbus_message_is_method_call(msg, "org.mpris.MediaPlayer2.Player", "Play")) {
        const char *data = load_state(&raw);
        char state[64];
        json_str_field(data, "state", state, sizeof(state));
        free(raw);
        raw = NULL;
        if (strcmp(state, "playing") != 0) {
            ipc_call_dyn("playback.toggle", "null", &raw);
            free(raw);
        }
        send_empty_reply(conn, msg);
        return DBUS_HANDLER_RESULT_HANDLED;
    }
    if (dbus_message_is_method_call(msg, "org.mpris.MediaPlayer2.Player", "Pause")) {
        const char *data = load_state(&raw);
        char state[64];
        json_str_field(data, "state", state, sizeof(state));
        free(raw);
        raw = NULL;
        if (strcmp(state, "playing") == 0) {
            ipc_call_dyn("playback.toggle", "null", &raw);
            free(raw);
        }
        send_empty_reply(conn, msg);
        return DBUS_HANDLER_RESULT_HANDLED;
    }
    if (dbus_message_is_method_call(msg, "org.mpris.MediaPlayer2.Player", "Next")) {
        ipc_call_dyn("playback.next", "null", &raw);
        free(raw);
        send_empty_reply(conn, msg);
        return DBUS_HANDLER_RESULT_HANDLED;
    }
    if (dbus_message_is_method_call(msg, "org.mpris.MediaPlayer2.Player", "Previous")) {
        ipc_call_dyn("playback.prev", "null", &raw);
        free(raw);
        send_empty_reply(conn, msg);
        return DBUS_HANDLER_RESULT_HANDLED;
    }
    if (dbus_message_is_method_call(msg, "org.mpris.MediaPlayer2.Player", "Stop")) {
        ipc_call_dyn("playback.stop", "null", &raw);
        free(raw);
        send_empty_reply(conn, msg);
        return DBUS_HANDLER_RESULT_HANDLED;
    }
    if (dbus_message_is_method_call(msg, "org.mpris.MediaPlayer2.Player", "Seek")) {
        dbus_int64_t offset = 0;
        if (!dbus_message_get_args(msg, NULL, DBUS_TYPE_INT64, &offset, DBUS_TYPE_INVALID)) {
            send_error_reply(conn, msg, DBUS_ERROR_INVALID_ARGS, "expected int64 offset");
            return DBUS_HANDLER_RESULT_HANDLED;
        }
        const char *data = load_state(&raw);
        double base = clamp_double(json_num_field(data, "position"), 0.0, MAX_TIME_SEC);
        double pos = clamp_double(base + ((double)offset / 1000000.0), 0.0, MAX_TIME_SEC);
        free(raw);
        raw = NULL;
        char params[128];
        snprintf(params, sizeof(params), "{\"seconds\":%.3f}", pos);
        ipc_call_dyn("playback.seek", params, &raw);
        free(raw);
        send_empty_reply(conn, msg);
        return DBUS_HANDLER_RESULT_HANDLED;
    }
    if (dbus_message_is_method_call(msg, "org.mpris.MediaPlayer2.Player", "SetPosition")) {
        const char *track_id = NULL;
        dbus_int64_t pos_us = 0;
        if (!dbus_message_get_args(msg, NULL, DBUS_TYPE_OBJECT_PATH, &track_id, DBUS_TYPE_INT64, &pos_us, DBUS_TYPE_INVALID)) {
            send_error_reply(conn, msg, DBUS_ERROR_INVALID_ARGS, "expected (object_path, int64)");
            return DBUS_HANDLER_RESULT_HANDLED;
        }
        double pos = clamp_double((double)pos_us / 1000000.0, 0.0, MAX_TIME_SEC);
        char params[128];
        snprintf(params, sizeof(params), "{\"seconds\":%.3f}", pos);
        ipc_call_dyn("playback.seek", params, &raw);
        free(raw);
        send_empty_reply(conn, msg);
        return DBUS_HANDLER_RESULT_HANDLED;
    }
    if (dbus_message_is_method_call(msg, "org.freedesktop.DBus.Properties", "Set")) {
        DBusMessageIter it, val;
        if (!dbus_message_iter_init(msg, &it) || dbus_message_iter_get_arg_type(&it) != DBUS_TYPE_STRING) {
            send_error_reply(conn, msg, DBUS_ERROR_INVALID_ARGS, "expected iface");
            return DBUS_HANDLER_RESULT_HANDLED;
        }
        const char *iface = NULL, *prop = NULL;
        dbus_message_iter_get_basic(&it, &iface);
        if (!dbus_message_iter_next(&it) || dbus_message_iter_get_arg_type(&it) != DBUS_TYPE_STRING) {
            send_error_reply(conn, msg, DBUS_ERROR_INVALID_ARGS, "expected property");
            return DBUS_HANDLER_RESULT_HANDLED;
        }
        dbus_message_iter_get_basic(&it, &prop);
        if (!dbus_message_iter_next(&it) || dbus_message_iter_get_arg_type(&it) != DBUS_TYPE_VARIANT) {
            send_error_reply(conn, msg, DBUS_ERROR_INVALID_ARGS, "expected variant");
            return DBUS_HANDLER_RESULT_HANDLED;
        }
        dbus_message_iter_recurse(&it, &val);
        if (strcmp(iface, "org.mpris.MediaPlayer2.Player") == 0) {
            if (strcmp(prop, "Volume") == 0 && dbus_message_iter_get_arg_type(&val) == DBUS_TYPE_DOUBLE) {
                double v = 0.0;
                dbus_message_iter_get_basic(&val, &v);
                if (!isfinite(v)) {
                    send_error_reply(conn, msg, DBUS_ERROR_INVALID_ARGS, "non-finite volume");
                    return DBUS_HANDLER_RESULT_HANDLED;
                }
                double clamped = clamp_double(v, 0.0, 1.0);
                int pct = (int)(clamped * 100.0 + 0.5);
                if (pct < 0) pct = 0;
                if (pct > 100) pct = 100;
                char params[64];
                snprintf(params, sizeof(params), "{\"volume\":%d}", pct);
                ipc_call_dyn("playback.volume.set", params, &raw);
                free(raw);
                send_empty_reply(conn, msg);
                return DBUS_HANDLER_RESULT_HANDLED;
            }
            if (strcmp(prop, "Shuffle") == 0 && dbus_message_iter_get_arg_type(&val) == DBUS_TYPE_BOOLEAN) {
                dbus_bool_t on = 0;
                dbus_message_iter_get_basic(&val, &on);
                ipc_call_dyn("playback.shuffle.set", on ? "{\"on\":true}" : "{\"on\":false}", &raw);
                free(raw);
                send_empty_reply(conn, msg);
                return DBUS_HANDLER_RESULT_HANDLED;
            }
            if (strcmp(prop, "LoopStatus") == 0 && dbus_message_iter_get_arg_type(&val) == DBUS_TYPE_STRING) {
                const char *s = NULL;
                dbus_message_iter_get_basic(&val, &s);
                int on = s && (strcmp(s, "Track") == 0 || strcmp(s, "Playlist") == 0);
                ipc_call_dyn("playback.repeat.set", on ? "{\"on\":true}" : "{\"on\":false}", &raw);
                free(raw);
                send_empty_reply(conn, msg);
                return DBUS_HANDLER_RESULT_HANDLED;
            }
        }
        send_error_reply(conn, msg, DBUS_ERROR_PROPERTY_READ_ONLY, "property not writable");
        return DBUS_HANDLER_RESULT_HANDLED;
    }
    if (dbus_message_is_method_call(msg, "org.freedesktop.DBus.Properties", "GetAll")) {
        const char *iface = NULL;
        if (!dbus_message_get_args(msg, NULL, DBUS_TYPE_STRING, &iface, DBUS_TYPE_INVALID) || !iface) {
            send_error_reply(conn, msg, DBUS_ERROR_INVALID_ARGS, "expected interface name");
            return DBUS_HANDLER_RESULT_HANDLED;
        }
        int is_player = (strcmp(iface, "org.mpris.MediaPlayer2.Player") == 0);
        int is_root = (strcmp(iface, "org.mpris.MediaPlayer2") == 0);
        if (!is_player && !is_root) {
            send_error_reply(conn, msg, DBUS_ERROR_UNKNOWN_INTERFACE, "unknown interface");
            return DBUS_HANDLER_RESULT_HANDLED;
        }
        const char *data = is_player ? load_state(&raw) : NULL;
        DBusMessage *reply = dbus_message_new_method_return(msg);
        if (!reply) {
            free(raw);
            return DBUS_HANDLER_RESULT_HANDLED;
        }
        DBusMessageIter iter, dict;
        dbus_message_iter_init_append(reply, &iter);
        dbus_message_iter_open_container(&iter, DBUS_TYPE_ARRAY, "{sv}", &dict);
        if (is_player) append_player_props(&dict, data);
        else append_root_props(&dict);
        dbus_message_iter_close_container(&iter, &dict);
        dbus_connection_send(conn, reply, NULL);
        dbus_message_unref(reply);
        free(raw);
        return DBUS_HANDLER_RESULT_HANDLED;
    }
    if (dbus_message_is_method_call(msg, "org.freedesktop.DBus.Properties", "Get")) {
        const char *iface = NULL;
        const char *prop = NULL;
        if (!dbus_message_get_args(msg, NULL, DBUS_TYPE_STRING, &iface, DBUS_TYPE_STRING, &prop, DBUS_TYPE_INVALID) || !iface || !prop) {
            send_error_reply(conn, msg, DBUS_ERROR_INVALID_ARGS, "expected (interface, property)");
            return DBUS_HANDLER_RESULT_HANDLED;
        }
        const char *data = load_state(&raw);
        DBusMessage *reply = dbus_message_new_method_return(msg);
        if (!reply) {
            free(raw);
            return DBUS_HANDLER_RESULT_HANDLED;
        }
        DBusMessageIter iter;
        dbus_message_iter_init_append(reply, &iter);
        if (!append_single_prop(&iter, iface, prop, data)) {
            dbus_message_unref(reply);
            free(raw);
            send_error_reply(conn, msg, DBUS_ERROR_UNKNOWN_PROPERTY, "unknown property");
            return DBUS_HANDLER_RESULT_HANDLED;
        }
        dbus_connection_send(conn, reply, NULL);
        dbus_message_unref(reply);
        free(raw);
        return DBUS_HANDLER_RESULT_HANDLED;
    }
    if (dbus_message_is_method_call(msg, "org.mpris.MediaPlayer2", "Raise") ||
        dbus_message_is_method_call(msg, "org.mpris.MediaPlayer2", "Quit")) {
        send_empty_reply(conn, msg);
        return DBUS_HANDLER_RESULT_HANDLED;
    }
    return DBUS_HANDLER_RESULT_NOT_YET_HANDLED;
}

int main(void) {
    signal(SIGPIPE, SIG_IGN);

    const char *override = getenv("EVOPLAYER_SOCKET");
    if (!override || !override[0]) override = getenv("EVOPLAYER_BLOOD_SOCKET");
    const char *runtime = getenv("XDG_RUNTIME_DIR");
    if (override && override[0]) {
        snprintf(socket_path, sizeof(socket_path), "%s", override);
    } else if (runtime && runtime[0]) {
        snprintf(socket_path, sizeof(socket_path), "%s/evoplayer.sock", runtime);
    } else {
        snprintf(socket_path, sizeof(socket_path), "/tmp/evoplayer-%lu/evoplayer.sock", (unsigned long)geteuid());
    }

    DBusError err;
    dbus_error_init(&err);
    DBusConnection *conn = dbus_bus_get(DBUS_BUS_SESSION, &err);
    if (!conn) {
        dbus_error_free(&err);
        return 1;
    }
    int r = dbus_bus_request_name(conn, BUS_NAME, DBUS_NAME_FLAG_DO_NOT_QUEUE, &err);
    if (dbus_error_is_set(&err) || r != DBUS_REQUEST_NAME_REPLY_PRIMARY_OWNER) {
        dbus_error_free(&err);
        return 1;
    }
    DBusObjectPathVTable vt = {0};
    vt.message_function = handle_msg;
    if (!dbus_connection_register_object_path(conn, OBJ_PATH, &vt, NULL)) {
        return 1;
    }

    last_state[0] = last_title[0] = last_artist[0] = last_album[0] = last_path[0] = last_art[0] = 0;
    uint64_t last_poll_ms = 0;
    for (;;) {
        if (!dbus_connection_read_write(conn, 50)) {
            break;
        }
        while (dbus_connection_dispatch(conn) == DBUS_DISPATCH_DATA_REMAINS) {}
        uint64_t now_ms = monotonic_ms();
        if (last_poll_ms != 0 && now_ms >= last_poll_ms && (now_ms - last_poll_ms) < 300u) {
            continue;
        }
        last_poll_ms = now_ms;
        char *raw = NULL;
        if (ipc_call_dyn("state.get", "null", &raw) != 0 || !raw) {
            continue;
        }
        const char *data = json_obj_find(raw, "data");
        if (!data || *data != '{') {
            free(raw);
            continue;
        }
        char state[64], title[512], artist[512], album[512], path[1024], art[1024];
        json_str_field(data, "state", state, sizeof(state));
        json_str_field(data, "title", title, sizeof(title));
        json_str_field(data, "artist", artist, sizeof(artist));
        json_str_field(data, "album", album, sizeof(album));
        json_str_field(data, "path", path, sizeof(path));
        json_str_field(data, "art", art, sizeof(art));
        double vol = clamp_double(json_num_field(data, "volume"), 0.0, 100.0);
        int volume = (int)(vol + 0.5);
        int shuffle = json_bool_field(data, "shuffle");
        int repeat = json_bool_field(data, "repeat");
        if (strcmp(state, last_state) != 0 || strcmp(title, last_title) != 0 ||
            strcmp(artist, last_artist) != 0 || strcmp(album, last_album) != 0 ||
            strcmp(path, last_path) != 0 || strcmp(art, last_art) != 0 ||
            volume != last_volume || shuffle != last_shuffle || repeat != last_repeat) {
            snprintf(last_state, sizeof(last_state), "%s", state);
            snprintf(last_title, sizeof(last_title), "%s", title);
            snprintf(last_artist, sizeof(last_artist), "%s", artist);
            snprintf(last_album, sizeof(last_album), "%s", album);
            snprintf(last_path, sizeof(last_path), "%s", path);
            snprintf(last_art, sizeof(last_art), "%s", art);
            last_volume = volume;
            last_shuffle = shuffle;
            last_repeat = repeat;
            DBusMessage *sig = dbus_message_new_signal(OBJ_PATH, "org.freedesktop.DBus.Properties", "PropertiesChanged");
            if (sig) {
                DBusMessageIter iter, dict, empty;
                dbus_message_iter_init_append(sig, &iter);
                const char *iface = "org.mpris.MediaPlayer2.Player";
                dbus_message_iter_append_basic(&iter, DBUS_TYPE_STRING, &iface);
                dbus_message_iter_open_container(&iter, DBUS_TYPE_ARRAY, "{sv}", &dict);
                append_player_props(&dict, data);
                dbus_message_iter_close_container(&iter, &dict);
                dbus_message_iter_open_container(&iter, DBUS_TYPE_ARRAY, "s", &empty);
                dbus_message_iter_close_container(&iter, &empty);
                dbus_connection_send(conn, sig, NULL);
                dbus_message_unref(sig);
            }
        }
        free(raw);
    }
    return 0;
}
