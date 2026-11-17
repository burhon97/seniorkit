#include <cstdlib>
#include <iostream>
#include <string>

#include "csv/csv.hpp"

// csvcount prints the number of fields in each record read from stdin.
int main() {
    std::string line;
    std::size_t lineno = 0;
    while (std::getline(std::cin, line)) {
        ++lineno;
        try {
            std::cout << csv::split(line).size() << '\n';
        } catch (const csv::ParseError& e) {
            std::cerr << "line " << lineno << ", byte " << e.offset() << ": " << e.what() << '\n';
            return EXIT_FAILURE;
        }
    }
    return EXIT_SUCCESS;
}
