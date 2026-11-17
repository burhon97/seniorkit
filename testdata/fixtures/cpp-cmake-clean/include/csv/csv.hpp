#pragma once

#include <stdexcept>
#include <string>
#include <string_view>
#include <vector>

namespace csv {

// ParseError reports malformed input and the byte offset where it was found.
class ParseError : public std::runtime_error {
public:
    ParseError(const std::string& what, std::size_t offset)
        : std::runtime_error(what), offset_(offset) {}

    [[nodiscard]] std::size_t offset() const noexcept { return offset_; }

private:
    std::size_t offset_;
};

// Fields longer than this are rejected, so hostile input cannot exhaust memory.
inline constexpr std::size_t max_field_size = 64 * 1024;

// split parses one CSV record (RFC 4180 quoting) into its fields.
// It throws ParseError on an unterminated quote, text after a closing quote,
// or a field longer than max_field_size.
[[nodiscard]] std::vector<std::string> split(std::string_view line);

}  // namespace csv
