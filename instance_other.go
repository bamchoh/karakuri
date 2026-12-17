//go:build !windows

package main

import "fmt"

func acquireInstanceLock(string) bool { return true }

func showError(title, message string) { fmt.Println(title + ": " + message) }
