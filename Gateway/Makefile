.PHONY: run build clean help generate-doc dev-run

GO=go

help:
	@echo "Доступные команды:"
	@echo "  generate-doc - Сгенерировать документацию API"
	@echo "  dev-run  - Запустить сервис без сборки"
	@echo "  build    - Собрать сервис"
	@echo "  run      - Запустить сервис"
	@echo "  clean    - Очистить скомпилированные файлы"

generate-doc:
	"$(MAKE)" -C .. generate-doc

dev-run:
	$(GO) run ./cmd

build: 
	$(GO) build -o ./bin/app ./cmd
	
run: build
	./bin/app

clean:
	$(GO) clean
	rm -rf ./bin
