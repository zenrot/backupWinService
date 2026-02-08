package service

import (
	"BackupService/internal/backup"
	"BackupService/internal/config"
	"context"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sys/windows/svc"
)

type service struct {
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	stopChan chan struct{}
}

func (m *service) Execute(args []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	const cmdsAccepted = svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPauseAndContinue

	// сообщаем о начале запуска
	changes <- svc.Status{State: svc.StartPending}
	log.Println("Backup service starting...")

	// инициализируем контекст и каналы
	m.ctx, m.cancel = context.WithCancel(context.Background())
	m.stopChan = make(chan struct{})

	exePath, err := os.Executable()
	if err != nil {
		log.Printf("Failed to get executable path: %v", err)
		changes <- svc.Status{State: svc.Stopped}
		return false, 1
	}

	configPath := filepath.Join(filepath.Dir(exePath), "config.yaml")
	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		log.Printf("Failed to load config: %v", err)
		changes <- svc.Status{State: svc.Stopped}
		return false, 1
	}

	// сообщаем что служба запущена
	changes <- svc.Status{State: svc.Running, Accepts: cmdsAccepted}
	log.Println("Backup service started successfully")

	// мониторинг в отдельной горутине
	m.wg.Add(1)
	go m.runMonitoring(cfg)

	for {
		select {
		case c := <-r:
			switch c.Cmd {
			case svc.Stop, svc.Shutdown:
				log.Println("Backup service stopping...")
				changes <- svc.Status{State: svc.StopPending}
				m.stop()
				m.wg.Wait() // graceful shutdown
				changes <- svc.Status{State: svc.Stopped}
				log.Println("Backup service stopped")
				return false, 0
			case svc.Pause:
				changes <- svc.Status{State: svc.Paused, Accepts: cmdsAccepted}
				log.Println("Backup service paused")
			case svc.Continue:
				changes <- svc.Status{State: svc.Running, Accepts: cmdsAccepted}
				log.Println("Backup service resumed")
			case svc.Interrogate:
				changes <- c.CurrentStatus
			}
		case <-m.ctx.Done():
			changes <- svc.Status{State: svc.StopPending}
			m.wg.Wait()
			changes <- svc.Status{State: svc.Stopped}
			return false, 0
		}
	}
}

func (m *service) runMonitoring(config *config.Config) {
	defer m.wg.Done()

	log.Printf("Monitoring started. Source: %s, Backup: %s",
		config.SourceDir, config.BackupDir)

	ticker := time.NewTicker(time.Duration(config.CheckInterval) * time.Second)
	defer ticker.Stop()

	// первый бэкап
	m.createBackup(config)

	for {
		select {
		case <-ticker.C:
			m.createBackup(config)
		case <-m.ctx.Done():
			log.Println("Monitoring stopped")
			return
		case <-m.stopChan:
			log.Println("Monitoring stopped via stop channel")
			return
		}
	}
}

func (m *service) createBackup(config *config.Config) {
	err := backup.CreateBackup(config)
	if err != nil {
		log.Printf("Backup failed: %v", err)
	} else {
		log.Printf("Backup completed successfully")
	}
}

func (m *service) stop() {
	if m.cancel != nil {
		m.cancel()
	}
	close(m.stopChan)
}

func RunService(name string) {
	err := svc.Run(name, &service{})
	if err != nil {
		log.Printf("Service failed: %v", err)
	}
}

func RunConsoleMode() {
	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("Failed to get executable path: %v", err)
	}

	configPath := filepath.Join(filepath.Dir(exePath), "config.yaml")
	config, err := config.LoadConfig(configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	log.Printf("Starting in console mode...")
	log.Printf("Source: %s", config.SourceDir)
	log.Printf("Backup: %s", config.BackupDir)
	log.Printf("Masks: %v", config.FileMasks)
	log.Printf("Check interval: %d seconds", config.CheckInterval)

	// контекст для graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigChan := make(chan os.Signal, 1)
		// signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
		<-sigChan
		log.Println("Received interrupt signal, shutting down...")
		cancel()
	}()

	err = backup.CreateBackup(config)
	if err != nil {
		log.Printf("Initial backup failed: %v", err)
	} else {
		log.Printf("Initial backup completed successfully")
	}

	ticker := time.NewTicker(time.Duration(config.CheckInterval) * time.Second)
	defer ticker.Stop()

	log.Printf("Monitoring started. Press Ctrl+C to stop.")

	for {
		select {
		case <-ticker.C:
			err := backup.CreateBackup(config)
			if err != nil {
				log.Printf("Backup failed: %v", err)
			} else {
				log.Printf("Backup completed successfully")
			}
		case <-ctx.Done():
			log.Println("Console mode stopped")
			return
		}
	}
}
