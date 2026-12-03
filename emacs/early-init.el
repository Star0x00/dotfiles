;;; early-init.el --- Settings that run before Emacs starts -*- lexical-binding: t; -*-
;; Emacs 27+ follows XDG: the configuration lives in $XDG_CONFIG_HOME/emacs/,
;; which is this directory. early-init only holds things that affect startup
;; speed and window flashing; everything else lives in init.el.

;; Packages are installed and activated by use-package in init.el; turn off the
;; automatic activation at startup.
(setq package-enable-at-startup nil)

;; Pin the XDG config directory explicitly. The "use ~/.config/emacs if it
;; exists" check is not reliable enough: as soon as ~/.emacs.d exists (even
;; empty) Emacs prefers it.
(setq user-emacs-directory (file-name-as-directory (expand-file-name "~/.config/emacs/")))

;; The native-compilation (.eln) cache defaults to ~/.config/emacs/eln-cache;
;; move it to the XDG cache directory.
(startup-redirect-eln-cache
 (expand-file-name "emacs/eln-cache/" (or (getenv "XDG_CACHE_HOME") "~/.cache")))

;; Disable menu bar, tool bar and scroll bars before the first frame exists, so
;; the window does not have to re-layout after being shown (which flashes).
(push '(menu-bar-lines . 0) default-frame-alist)
(push '(tool-bar-lines . 0) default-frame-alist)
(push '(vertical-scroll-bars) default-frame-alist)

;; The GUI font belongs here as well: setting it before the first frame exists
;; avoids drawing once with the default font and then changing it, which shows
;; up as a font size jump at startup.
;;
;; The size is 13.5 pt, not 14: at this DPI 14 pt realises to 19 px per em, where
;; the Latin advance is 11 px and the CJK fallback's is 23 px. 23 is not twice 11,
;; so mixed lines cannot be laid out on the frame's 11 px column grid and
;; scrolling through CJK text turns into per-glyph positioning. 13.5 pt realises
;; to 18 px: 11 px Latin, 22 px CJK, exactly 2:1. After changing the size, check
;; the ratio again with M-x my/font-grid-check.
;;
;; The syntax is "family-size"; :height is in 1/10 pt while this form takes
;; points (fractions allowed). TTY frames ignore the font parameter, so the size
;; in a terminal is whatever the terminal uses.
(push '(font . "Ioskeley Mono Term-13.5") default-frame-alist)

;; No splash screen, no echo-area hint; go straight to *scratch*.
(setq inhibit-startup-screen t
      inhibit-startup-echo-area-message (user-login-name)
      initial-scratch-message nil)

;;; ---------------------------------------------------------------------------
;;; Startup optimizations: GC and file-name handlers
;;; (the approach is taken from minimal-emacs.d)
;;; ---------------------------------------------------------------------------
;; Prefer a newer .el over an older .elc when loading.
(setq load-prefer-newer t)

;; Raise the GC threshold and percentage while starting up, then restore them
;; once loading is done (see my/restore-gc). Without this, Emacs collects while
;; packages are still being loaded, which makes startup noticeably slower.
(setq gc-cons-threshold most-positive-fixnum
      gc-cons-percentage 1.0)

(defun my/restore-gc ()
  "Restore normal garbage collection settings."
  (setq gc-cons-threshold (* 32 1024 1024)
        gc-cons-percentage 0.1))

;; Wait a few seconds before restoring: right after startup there is still a
;; burst of allocation (first redisplay, package initialization) and restoring
;; instantly would trigger a full GC. Timers do not run in batch mode, where
;; the high threshold is harmless anyway.
(add-hook 'emacs-startup-hook
          (lambda () (run-with-timer 5 nil #'my/restore-gc)))

;; Every file operation runs the regexps in file-name-handler-alist (TRAMP,
;; gzip, encrypted files). During startup keep only the gzip handler: Fedora
;; ships its Lisp as .el.gz and dropping that handler breaks loading. The rest
;; are merged back when startup is done.
(defvar my/file-name-handler-alist file-name-handler-alist)

(defun my/respect-file-handlers (fn args-left)
  "Around `command-line-1': keep file handlers when FILES are opened.
File names on the command line can be TRAMP paths, so the handlers have to be
in place while they are processed."
  (let ((file-name-handler-alist (if args-left
                                     my/file-name-handler-alist
                                   file-name-handler-alist)))
    (funcall fn args-left)))

(defun my/restore-file-name-handlers ()
  "Restore `file-name-handler-alist' and drop the `command-line-1' advice."
  (advice-remove 'command-line-1 #'my/respect-file-handlers)
  (setq file-name-handler-alist
        (delete-dups (append file-name-handler-alist my/file-name-handler-alist))))

(when (not noninteractive)
  (setq file-name-handler-alist
        (seq-filter (lambda (handler) (eq (cdr handler) 'jka-compr-handler))
                    my/file-name-handler-alist))
  (advice-add 'command-line-1 :around #'my/respect-file-handlers)
  (add-hook 'emacs-startup-hook #'my/restore-file-name-handlers))
