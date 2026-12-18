.PHONY: build run clean
build:
	swift build -c release
run: build
	.build/release/DuoHost $(ARGS)
clean:
	rm -rf .build
