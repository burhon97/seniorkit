#pragma once

#include <memory>
#include <mutex>
#include <string>

using namespace std;

struct Note {
    string owner;
    string body;
};

class Store {
public:
    void put(auto_ptr<Note> note);
    std::mutex mu;
};
