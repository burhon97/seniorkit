CC ?= cc
CFLAGS ?= -O2

notesd: src/notesd.c src/crypto.c
	$(CC) $(CFLAGS) -o notesd src/notesd.c src/crypto.c -lssl -lcrypto -lsqlite3 -lcurl
