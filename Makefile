build:
	GOOS=windows GOARCH=arm64 go build -o backup-service.exe "cmd/BackupService/main.go"

deploy: build
	cp backup-service.exe '/Users/alexey/Documents/Документы — Mac/BSIT'
	cp config.yaml '/Users/alexey/Documents/Документы — Mac/BSIT'

clean:
	rm -f backup-service.exe

.PHONY: build deploy clean