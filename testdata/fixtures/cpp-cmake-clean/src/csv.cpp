#include "csv/csv.hpp"

namespace csv {
namespace {

void append(std::string& field, char c, std::size_t offset) {
    if (field.size() >= max_field_size) {
        throw ParseError("field too long", offset);
    }
    field.push_back(c);
}

}  // namespace

std::vector<std::string> split(std::string_view line) {
    std::vector<std::string> fields;
    std::string field;
    bool quoted = false;
    bool closed = false;

    for (std::size_t i = 0; i < line.size(); ++i) {
        const char c = line[i];
        if (quoted) {
            if (c != '"') {
                append(field, c, i);
            } else if (i + 1 < line.size() && line[i + 1] == '"') {
                append(field, '"', i);
                ++i;
            } else {
                quoted = false;
                closed = true;
            }
        } else if (c == ',') {
            fields.push_back(std::move(field));
            field.clear();
            closed = false;
        } else if (closed) {
            throw ParseError("text after closing quote", i);
        } else if (c == '"' && field.empty()) {
            quoted = true;
        } else {
            append(field, c, i);
        }
    }
    if (quoted) {
        throw ParseError("unterminated quote", line.size());
    }
    fields.push_back(std::move(field));
    return fields;
}

}  // namespace csv
