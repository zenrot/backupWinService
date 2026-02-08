package main

import (
	"BackupService/internal/service"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	serviceName        = "BackupService"
	serviceDisplayName = "Backup Service New"
	serviceDescription = "Automated file backup service"
)

func main() {
	if len(os.Args) > 1 {
		if err := handleCommand(os.Args[1]); err != nil {
			log.Fatalf("Command failed: %v", err)
		}
		return
	}

	isInteractive, err := svc.IsWindowsService()
	if err != nil {
		log.Fatalf("Failed to determine if running as service: %v", err)
	}

	if isInteractive {
		service.RunService(serviceName)
	} else {
		fmt.Println("Running in console mode...")
		service.RunConsoleMode()
	}
}

func handleCommand(command string) error {
	switch strings.ToLower(command) {
	case "install":
		return installService()
	case "uninstall":
		return uninstallService()
	case "start":
		return startService()
	case "stop":
		return stopService()
	case "run":
		service.RunConsoleMode()
		return nil
	default:
		fmt.Printf("Unknown command: %s\n", command)
		fmt.Println("Available commands: install, uninstall, start, stop, run")
		return nil
	}
}

func installService() error {
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to get executable path: %v", err)
	}

	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("failed to connect to service manager: %v", err)
	}
	defer m.Disconnect()

	// Проверяем существование службы
	existingService, err := m.OpenService(serviceName)
	if err == nil {
		existingService.Close()
		log.Println("Service already exists, reinstalling...")
		if err := uninstallService(); err != nil {
			return fmt.Errorf("failed to remove existing service: %v", err)
		}
		// Даем время на удаление
		time.Sleep(2 * time.Second)
	}

	serviceConfig := mgr.Config{
		ServiceType:      windows.SERVICE_WIN32_OWN_PROCESS,
		StartType:        mgr.StartAutomatic,
		ErrorControl:     mgr.ErrorNormal,
		DisplayName:      serviceDisplayName,
		Description:      serviceDescription,
		DelayedAutoStart: true, // Запуск с задержкой для избежания конфликтов при загрузке
	}

	s, err := m.CreateService(serviceName, exePath, serviceConfig)
	if err != nil {
		return fmt.Errorf("failed to create service: %v", err)
	}
	defer s.Close()

	log.Println("Service installed successfully")
	log.Println("Use 'start' command to start the service")
	return nil
}

func uninstallService() error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("failed to connect to service manager: %v", err)
	}
	defer m.Disconnect()

	s, err := m.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("service %s is not installed", serviceName)
	}
	defer s.Close()

	// Останавливаем службу перед удалением
	status, err := s.Query()
	if err == nil && status.State != svc.Stopped {
		log.Println("Stopping service...")
		if _, err := s.Control(svc.Stop); err != nil {
			log.Printf("Warning: could not stop service: %v", err)
		}
		// Ждем остановки
		time.Sleep(3 * time.Second)
	}

	if err := s.Delete(); err != nil {
		return fmt.Errorf("failed to delete service: %v", err)
	}

	log.Println("Service uninstalled successfully")
	return nil
}

func startService() error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("failed to connect to service manager: %v", err)
	}
	defer m.Disconnect()

	s, err := m.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("service %s is not installed", serviceName)
	}
	defer s.Close()

	if err := s.Start(); err != nil {
		return fmt.Errorf("failed to start service: %v", err)
	}

	log.Println("Service started successfully")
	return nil
}

func stopService() error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("failed to connect to service manager: %v", err)
	}
	defer m.Disconnect()

	s, err := m.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("service %s is not installed", serviceName)
	}
	defer s.Close()

	status, err := s.Query()
	if err != nil {
		return fmt.Errorf("failed to query service status: %v", err)
	}

	if status.State == svc.Stopped {
		log.Println("Service is already stopped")
		return nil
	}

	if _, err := s.Control(svc.Stop); err != nil {
		return fmt.Errorf("failed to stop service: %v", err)
	}

	// Ждем остановки
	time.Sleep(2 * time.Second)
	log.Println("Service stopped successfully")
	return nil
}
