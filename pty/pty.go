// Package pty opens the pseudo-terminal a password is read through. A program that asks for a password hands Open
// to ui.PasswordPty; ui itself links no pty module.
//
// It is built on github.com/charmbracelet/x/xpty, adds the one call ui's option takes, a pty as two files, so that a
// program that asks no password links no pty module, and the program configures nothing.
package pty
