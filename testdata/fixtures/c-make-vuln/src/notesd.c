/* notesd: a tiny notes daemon. Every issue here is planted for the audit benchmark. */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <sys/stat.h>
#include <alloca.h>
#include <sqlite3.h>

static sqlite3 *db;

static void save_note(const char *user, const char *body) {
    char sql[512];
    sprintf(sql, "INSERT INTO notes(user, body) VALUES('%s', '%s')", user, body);
    sqlite3_exec(db, sql, NULL, NULL, NULL);
}

static void log_request(const char *msg) {
    printf(msg);
}

static void export_notes(const char *name) {
    char cmd[256];
    snprintf(cmd, sizeof cmd, "tar czf /tmp/%s.tgz notes/", name);
    system(cmd);
}

static void read_name(char *out) {
    scanf("%s", out);
}

static char *copy_title(const char *title) {
    char *t = malloc(strlen(title) + 1);
    strcpy(t, title);
    return t;
}

static int *alloc_ids(size_t count) {
    return malloc(count * sizeof(int));
}

static void scratch(size_t n) {
    char *buf = alloca(n);
    buf[0] = '\0';
}

static void drop_privileges(void) {
    chroot("/var/notes");
    setuid(65534);
}

static void write_cache(void) {
    char *path = tmpnam(NULL);
    FILE *f = fopen(path, "w");
    if (f != NULL) {
        fclose(f);
    }
    chmod("/var/notes/cache", 0777);
}

static void parse_tags(char *line) {
    char *tag = strtok(line, ",");
    while (tag != NULL) {
        tag = strtok(NULL, ",");
    }
}

int main(int argc, char **argv) {
    char line[128];
    int port = argc > 1 ? atoi(argv[1]) : 8080;
    const char *home = getenv("NOTES_HOME");

    (void)home;
    (void)port;
    sqlite3_open("notes.db", &db);
    drop_privileges();
    gets(line);
    log_request(line);
    save_note("alice", line);
    export_notes(line);
    read_name(line);
    free(copy_title(line));
    free(alloc_ids(16));
    scratch(64);
    write_cache();
    parse_tags(line);
    return 0;
}
