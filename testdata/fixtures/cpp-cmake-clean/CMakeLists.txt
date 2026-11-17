cmake_minimum_required(VERSION 3.20)
project(csv VERSION 0.1.0 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
set(CMAKE_EXPORT_COMPILE_COMMANDS ON)

option(CSV_SANITIZE "Build with AddressSanitizer and UBSan" OFF)

add_compile_options(-Wall -Wextra -Wpedantic -Wconversion -Wshadow -Wnon-virtual-dtor)
if(CSV_SANITIZE)
  add_compile_options(-fsanitize=address,undefined -fno-omit-frame-pointer)
  add_link_options(-fsanitize=address,undefined)
endif()

add_library(csv src/csv.cpp)
target_include_directories(csv PUBLIC include)

add_executable(csvcount src/main.cpp)
target_link_libraries(csvcount PRIVATE csv)

enable_testing()
add_executable(test_csv tests/test_csv.cpp)
target_link_libraries(test_csv PRIVATE csv)
add_test(NAME csv COMMAND test_csv)
