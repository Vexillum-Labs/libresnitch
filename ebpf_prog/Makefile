CLANG ?= clang
CFLAGS := -O2 -g -target bpf -D__TARGET_ARCH_x86

PROGS := opensnitch.o opensnitch-dns.o opensnitch-procs.o

all: $(PROGS)

%.o: %.c
	$(CLANG) $(CFLAGS) -c $< -o $@

clean:
	rm -f $(PROGS)
