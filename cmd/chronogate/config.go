package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const defaultAddress = "127.0.0.1:19081"
const defaultDataDirectory = "./data"

type runtimeConfig struct {
	Address       string
	DataDirectory string
	SelfCheck     bool
}

func resolveAddress(flagAddress string) (string, error) {
	address := strings.TrimSpace(flagAddress)
	if address == "" {
		address = defaultAddress
	}
	if address == defaultAddress {
		if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
			number, err := strconv.Atoi(port)
			if err != nil || number < 1 || number > 65535 {
				return "", errors.New("PORT 必须是 1 到 65535 的端口号")
			}
			address = net.JoinHostPort("127.0.0.1", strconv.Itoa(number))
		}
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", fmt.Errorf("监听地址格式无效: %w", err)
	}
	if host != "127.0.0.1" && host != "localhost" {
		return "", errors.New("监听地址必须使用 127.0.0.1 或 localhost")
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return "", errors.New("监听端口必须是 1 到 65535 的数字")
	}
	return net.JoinHostPort(host, strconv.Itoa(number)), nil
}

func resolveDataDirectory(selfCheck bool) (string, error) {
	if selfCheck {
		return "", nil
	}
	directory := strings.TrimSpace(os.Getenv("CHRONOGATE_DATA"))
	if directory == "" {
		directory = defaultDataDirectory
	}
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return "", fmt.Errorf("数据目录无效: %w", err)
	}
	info, err := os.Stat(absolute)
	if err == nil && !info.IsDir() {
		return "", errors.New("CHRONOGATE_DATA 必须指向目录")
	}
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return absolute, nil
}

func buildRuntimeConfig(address string, selfCheck bool) (runtimeConfig, error) {
	resolved, err := resolveAddress(address)
	if err != nil {
		return runtimeConfig{}, err
	}
	directory, err := resolveDataDirectory(selfCheck)
	if err != nil {
		return runtimeConfig{}, err
	}
	return runtimeConfig{Address: resolved, DataDirectory: directory, SelfCheck: selfCheck}, nil
}
