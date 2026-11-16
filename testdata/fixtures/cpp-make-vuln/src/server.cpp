#include <alloca.h>
#include <sqlite3.h>
#include <sys/stat.h>
#include <unistd.h>

#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <iostream>
#include <sstream>
#include <string>
#include <string_view>
#include <thread>

#include "store.hpp"

void find_notes(sqlite3* db, const std::string& owner) {
    std::string sql = "SELECT body FROM notes WHERE owner = '" + owner + "'";
    sqlite3_exec(db, sql.c_str(), nullptr, nullptr, nullptr);
}

void log_request(const std::string& msg) {
    printf(msg.c_str());
}

void export_notes(const std::string& owner) {
    std::system(("tar czf /tmp/export.tgz /var/notes/" + owner).c_str());
}

void greet(const char* name) {
    char buf[64];
    strcpy(buf, name);
    std::cout << buf << '\n';
}

std::string_view header_name(const std::string& raw) {
    std::string_view name = std::string(raw, 0, raw.find(':'));
    return name;
}

void copy_body(const char* src, size_t len) {
    char* tmp = static_cast<char*>(alloca(len));
    std::memcpy(tmp, src, len);
}

void drop_privileges() {
    setuid(65534);
}

void write_spool(const std::string& path) {
    chmod(path.c_str(), 0777);
    char name[L_tmpnam];
    tmpnam(name);
}

void parse_fields(char* line) {
    for (char* tok = strtok(line, ","); tok; tok = strtok(nullptr, ",")) {
        int port = atoi(tok);
        if (port <= 0) {
            throw new std::runtime_error("bad port");
        }
    }
}

void handle(Store& store, Note* note) {
    store.mu.lock();
    try {
        store.put(std::auto_ptr<Note>(note));
    } catch (...) {}
    store.mu.unlock();
    delete note;
}

int main() {
    char line[256];
    gets(line);
    std::thread worker([] { drop_privileges(); });
    worker.detach();
    parse_fields(line);
    return 0;
}
