;;; my-ui.el --- Theme, fonts and display behavior -*- lexical-binding: t; -*-

;;; Commentary:
;; Everything about how Emacs looks and how text is laid out on screen: the
;; theme and mode line (including following the desktop's light/dark setting),
;; fonts, line numbers, scrolling, and the visual feedback of editing (cursor,
;; parens, bell).
;;
;; The theme is the two ayu variants. daynight.service flips color-scheme at
;; 07:00 / 18:00 with gsettings, and GTK and flatpak apps read it back through
;; xdg-desktop-portal (org.freedesktop.appearance). Emacs reads the same value,
;; so it switches together with the wallpaper and the GTK theme. D-Bus signals
;; are not reliable in containers, hence the 30 second poll (a switch is at most
;; half a minute late).

;; Declarations so byte-compiling this file does not warn about symbols that the
;; packages and the display engine define at load time.
(declare-function dbus-call-method "dbus" t &rest args)
(declare-function doom-modeline-mode "doom-modeline" (&optional arg))
(declare-function doom-themes-neotree-config "doom-themes")
(declare-function doom-themes-org-config "doom-themes")
(declare-function doom-themes-treemacs-config "doom-themes")
(declare-function doom-themes-visual-bell-config "doom-themes")
(defvar display-line-numbers-type)
(defvar pixel-scroll-precision-interpolate-mice)
(defvar pixel-scroll-precision-interpolate-page)
(defvar pixel-scroll-precision-use-momentum)
(defvar text-scale-mode-step)

;;; Code:

;;; Theme and mode line

(use-package doom-themes
  :custom
  ;; Global settings (defaults)
  (doom-themes-enable-bold t)   ; if nil, bold is universally disabled
  (doom-themes-enable-italic t) ; if nil, italics are universally disabled
  ;; for treemacs users
  (doom-themes-treemacs-theme "doom-atom") ; use "doom-colors" for less minimal icon theme
  :config
  ;; Flash the mode line on errors
  (doom-themes-visual-bell-config)
  ;; Custom neotree theme (nerd-icons must be installed!)
  (doom-themes-neotree-config)
  ;; Or for treemacs users
  (doom-themes-treemacs-config)
  ;; Fix and improve org-mode's native fontification
  (doom-themes-org-config))

(use-package doom-modeline
  :init (doom-modeline-mode 1)
  :custom
  (doom-modeline-support-imenu t)
  (doom-modeline-height 25)
  (doom-modeline-bar-width 4))

(defvar my/themes '((light . doom-ayu-light)
                    (dark  . doom-ayu-dark))
  "Theme to use for each desktop appearance.")

(defvar my/follow-desktop-appearance t
  "Non-nil means switch the theme when the desktop color scheme changes.")

(defun my/desktop-appearance (&optional timeout)
  "Return `light' or `dark' as reported by the settings portal, else nil.
TIMEOUT is the D-Bus call timeout in milliseconds, 1000 by default."
  (when (require 'dbus nil t)
    (condition-case nil
        (pcase (car-safe (car-safe (dbus-call-method
                                    :session "org.freedesktop.portal.Desktop"
                                    "/org/freedesktop/portal/desktop"
                                    "org.freedesktop.portal.Settings" "Read"
                                    :timeout (or timeout 1000)
                                    :string "org.freedesktop.appearance"
                                    :string "color-scheme")))
          ;; Values of org.freedesktop.appearance color-scheme:
          ;; 1 dark, 2 light, 0 no preference.
          (1 'dark)
          (2 'light))
      (error nil))))

(defun my/apply-appearance (appearance)
  "Load the theme for APPEARANCE, replacing whichever theme is enabled."
  (let ((theme (alist-get appearance my/themes)))
    (unless (equal custom-enabled-themes (list theme))
      (mapc #'disable-theme custom-enabled-themes)
      ;; frame-background-mode decides which branch of `(background light)' face
      ;; specs is used; a theme only sets colors and leaves this variable alone.
      (setq frame-background-mode appearance)
      (load-theme theme t)
      (dolist (frame (frame-list))
        (frame-set-background-mode frame)))))

(defun my/sync-appearance ()
  "Switch the theme if the desktop color scheme changed."
  (when my/follow-desktop-appearance
    ;; Short timeout: this runs from a timer, so a dead portal must not block
    ;; editing for a full second every 30 seconds.
    (let ((appearance (my/desktop-appearance 250)))
      (when appearance
        (my/apply-appearance appearance)))))

(defun my/set-appearance (appearance)
  "Switch to APPEARANCE and stop following the desktop.
Calling this interactively picks light or dark by hand; following stays off
until `my/follow-desktop-appearance' is set back to t (or Emacs restarts)."
  (interactive (list (intern (completing-read "Appearance: " '("light" "dark") nil t))))
  (setq my/follow-desktop-appearance nil)
  (my/apply-appearance appearance))

;; Pick the theme for the current appearance at startup, then re-check every 30
;; seconds.
(my/apply-appearance (or (my/desktop-appearance) 'dark))
(run-with-timer 30 30 #'my/sync-appearance)

;;; Line numbers

;; Absolute numbers are enough with vanilla keybindings, jumping is M-g g.
(setq display-line-numbers-type 'absolute)
(global-display-line-numbers-mode 1)
(dolist (hook '(term-mode-hook eshell-mode-hook vterm-mode-hook))
  (add-hook hook (lambda () (display-line-numbers-mode -1))))

;;; Fonts

;; The GUI font size lives in default-frame-alist in early-init.el (GUI only,
;; ignored on TTY). Only the CJK fallback is set here, because it needs an
;; existing frame. Temporary scaling: C-x C-+ / C-x C-- / C-x C-0
(when (display-graphic-p)
  ;; Point Han characters at a monospaced CJK font; otherwise they fall back to
  ;; a proportional one. No size is given so it follows the frame font.
  (set-fontset-font t 'han "Maple Mono NF CN"))

(defun my/font-grid-check ()
  "Report whether CJK glyphs are exactly twice as wide as Latin ones.
Only a 2:1 ratio puts CJK text on the frame's column grid; anything else makes
Emacs position every CJK glyph individually and scrolling through it stutters."
  (interactive)
  (unless (display-graphic-p)
    (user-error "Needs a GUI frame: terminals have no pixel widths"))
  (let* ((latin (/ (float (string-pixel-width "aaaaaaaaaa")) 10))
         (cjk (/ (float (string-pixel-width "中中中中中")) 5))
         (ratio (/ cjk latin)))
    (message "%s: Latin %.2f px, CJK %.2f px, ratio %.3f (want 2.000)"
             (if (= ratio 2.0) "OK" "MISMATCH") latin cjk ratio)))

;; Skip the bidirectional scan: there is no RTL text here and long CJK paragraphs
;; pay for it on every redisplay.
(setq bidi-inhibit-bpa t
      bidi-display-reordering 'left-to-right
      bidi-paragraph-direction 'left-to-right)

;;; Scrolling

;; Pixel-level scrolling in the GUI (wheel/trackpad scrolls by pixels, paging is
;; animated). Terminals have no pixels and their character grid scrolls by whole
;; lines, so this stays GUI-only.
(setq scroll-margin 4                 ; start scrolling 4 lines from the edge
      scroll-conservatively 101       ; smooth scrolling, no half-screen jumps
      scroll-error-top-bottom t       ; C-v/M-v jump to the boundary before signalling
      scroll-preserve-screen-position t ; keep point on the same screen line when paging
      auto-window-vscroll nil         ; no half-screen jitter on long lines
      hscroll-margin 2                ; start horizontal scrolling 2 columns early
      hscroll-step 1
      pixel-scroll-precision-interpolate-mice t  ; interpolate the mouse wheel too
      pixel-scroll-precision-interpolate-page nil ; no animation for PageUp/PageDown
      ;; Inertial scrolling feels closer to native apps on a trackpad; set it
      ;; back to nil if it feels floaty with a wheel mouse.
      pixel-scroll-precision-use-momentum nil)
(when (display-graphic-p)
  (pixel-scroll-precision-mode 1))

;;; Cursor, parens and bell

(setq ring-bell-function #'ignore     ; no beeping
      ;; One text-scale step is 6%: the default step is too coarse to be useful.
      text-scale-mode-step 1.06
      delete-pair-blink-delay 0.03)   ; do not blink so long after delete-pair
(show-paren-mode 1)                   ; highlight the matching bracket
(blink-cursor-mode -1)

(provide 'my-ui)
;;; my-ui.el ends here
