#include <cstdlib>
#include <iostream>
#include <string>
#include <vector>

#include "csv/csv.hpp"

namespace {

int failures = 0;

void expect(bool ok, const char* what) {
    if (!ok) {
        std::cerr << "FAIL: " << what << '\n';
        ++failures;
    }
}

bool throws(std::string_view line) {
    try {
        (void)csv::split(line);
    } catch (const csv::ParseError&) {
        return true;
    }
    return false;
}

}  // namespace

int main() {
    expect(csv::split("a,b,c") == std::vector<std::string>{"a", "b", "c"}, "plain fields");
    expect(csv::split("") == std::vector<std::string>{""}, "empty line is one empty field");
    expect(csv::split("a,,") == std::vector<std::string>{"a", "", ""}, "empty fields");
    expect(csv::split(R"("x,y",z)") == std::vector<std::string>{"x,y", "z"}, "quoted comma");
    expect(csv::split(R"("say ""hi""")") == std::vector<std::string>{R"(say "hi")"}, "escaped quote");
    expect(throws(R"("open)"), "unterminated quote");
    expect(throws(R"("a"b)"), "text after closing quote");
    expect(throws(std::string(csv::max_field_size + 1, 'x')), "field too long");
    expect(!throws(std::string(csv::max_field_size, 'x')), "field at the limit");
    return failures == 0 ? EXIT_SUCCESS : EXIT_FAILURE;
}
