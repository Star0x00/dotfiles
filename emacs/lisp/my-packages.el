;;; my-packages.el --- XDG directories, package.el and use-package -*- lexical-binding: t; -*-

;;; Commentary:
;; The configuration lives in ~/.config/emacs (symlinked by mise to
;; ~/dotfiles/emacs), downloaded packages go to the data dir, mutable state
;; (backups, custom-file) to the state dir, all split up following XDG.

;; Declarations for options that only exist once their package is loaded;
;; without them byte-compiling this file (flymake does that on the fly) warns
;; about every assignment to one of them.
(defvar bookmark-default-file)
(defvar project-list-file)
(defvar recentf-save-file)
(defvar save-place-file)
(defvar savehist-file)
(defvar transient-history-file)
(defvar transient-values-file)

;;; Code:

(require 'xdg)

(defvar my/data-directory (expand-file-name "emacs/" (xdg-data-home)))
(defvar my/state-directory (expand-file-name "emacs/" (xdg-state-home)))

(dolist (dir (list (expand-file-name "elpa/" my/data-directory)
                   (expand-file-name "backups/" my/state-directory)
                   (expand-file-name "auto-save/" my/state-directory)
                   (expand-file-name "transient/" my/state-directory)))
  (make-directory dir t))

(setq package-user-dir (expand-file-name "elpa/" my/data-directory)
      ;; Variables written by Customize go to the state dir; the repo keeps only
      ;; hand-written configuration.
      custom-file (expand-file-name "custom.el" my/state-directory)
      backup-directory-alist `(("." . ,(expand-file-name "backups/" my/state-directory)))
      auto-save-file-name-transforms `((".*" ,(expand-file-name "auto-save/" my/state-directory) t))
      auto-save-list-file-prefix (expand-file-name "auto-save/.saves" my/state-directory)
      ;; Modes that write their own state files: point them all at the state
      ;; dir so only configuration stays in the repo.
      recentf-save-file (expand-file-name "recentf" my/state-directory)
      save-place-file (expand-file-name "places" my/state-directory)
      savehist-file (expand-file-name "history" my/state-directory)
      bookmark-default-file (expand-file-name "bookmarks" my/state-directory)
      transient-history-file (expand-file-name "transient/history.el" my/state-directory)
      transient-values-file (expand-file-name "transient/values.el" my/state-directory)
      project-list-file (expand-file-name "projects.eld" my/state-directory))
(load custom-file :noerror)

;; GNU ELPA + NonGNU ELPA + MELPA, declarative install with use-package.
(require 'package)
(setq package-archives '(("gnu"    . "https://elpa.gnu.org/packages/")
                         ("nongnu" . "https://elpa.nongnu.org/nongnu/")
                         ("melpa"  . "https://melpa.org/packages/"))
      ;; Prefer the official archives when a package exists in several; MELPA is
      ;; only a fallback.
      package-archive-priorities '(("gnu" . 30) ("nongnu" . 20) ("melpa" . 10))
      ;; Native-compile on install instead of waiting for the first load.
      package-native-compile t)
(package-initialize)
(unless package-archive-contents
  (package-refresh-contents))

(require 'use-package)
(setq use-package-always-ensure t)

(provide 'my-packages)
;;; my-packages.el ends here
