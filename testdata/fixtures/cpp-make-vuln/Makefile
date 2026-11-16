CXX ?= c++
CXXFLAGS ?= -O2 -std=c++17

notes-server: src/server.cpp src/crypto.cpp
	$(CXX) $(CXXFLAGS) -Iinclude -o notes-server src/server.cpp src/crypto.cpp -lssl -lcrypto -lsqlite3 -lcurl
