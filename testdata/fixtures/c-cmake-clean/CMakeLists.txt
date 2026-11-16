cmake_minimum_required(VERSION 3.20)
project(kv VERSION 0.1.0 LANGUAGES C)

set(CMAKE_C_STANDARD 11)
set(CMAKE_C_STANDARD_REQUIRED ON)
set(CMAKE_C_EXTENSIONS OFF)
set(CMAKE_EXPORT_COMPILE_COMMANDS ON)

option(KV_SANITIZE "Build with AddressSanitizer and UBSan" OFF)

add_compile_options(-Wall -Wextra -Wpedantic -Wformat=2 -Wconversion)
if(KV_SANITIZE)
  add_compile_options(-fsanitize=address,undefined -fno-omit-frame-pointer)
  add_link_options(-fsanitize=address,undefined)
endif()

add_library(kv src/kv.c)
target_include_directories(kv PUBLIC include)

add_executable(kvtool src/main.c)
target_link_libraries(kvtool PRIVATE kv)

enable_testing()
add_executable(test_kv tests/test_kv.c)
target_link_libraries(test_kv PRIVATE kv)
add_test(NAME kv COMMAND test_kv)
