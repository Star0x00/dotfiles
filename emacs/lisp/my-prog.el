;;; my-prog.el --- Editing behavior, completion, tree-sitter and eglot -*- lexical-binding: t; -*-

;;; Commentary:
;; Everything that decides how Emacs edits and what it does with code:
;;   1. Editing basics: habits, the modes that are always on, the minibuffer.
;;   2. Completion: which-key, the minibuffer and in-buffer candidates.
;;   3. Tree-sitter: where grammars live and how to install the missing ones.
;;   4. C and Zig: which major modes are used.
;;   5. Flymake: how diagnostics are shown.
;;   6. Eglot: how clangd and zls are started.
;;   7. Built-in tooling: Dired, compilation output, diff, ediff.
;; Programs are found through `exec-path', which comes from the environment; this
;; file does not touch it.

;; Declarations so byte-compiling this file (flymake does that on the fly) does
;; not warn about symbols that the packages and the libraries define at load
;; time.
(defvar ansi-color-for-comint-mode)
(defvar dabbrev-upcase-means-case-search)
(defvar diff-font-lock-prettify)
(defvar dired-free-space)
(defvar ediff-window-setup-function)
(defvar flymake-error-bitmap)
(defvar flymake-note-bitmap)
(defvar flymake-warning-bitmap)
(defvar my/data-directory)
(defvar which-key-idle-delay)
(defvar ghostel-semi-char-mode-map)
(defvar ghostel-eval-cmds)
(declare-function cape-dabbrev "cape")
(declare-function cape-file "cape")
(declare-function ediff-setup-windows-plain "ediff-wind")
(declare-function global-corfu-mode "corfu" (&optional arg))
(declare-function marginalia-mode "marginalia" (&optional arg))
(declare-function vertico-mode "vertico" (&optional arg))
(declare-function ghostel-send-key "ghostel" (&optional argv &optional argv))

;;; Code:

;;; Editing basics

;; Small changes every Emacs beginner ends up making.
(setq-default indent-tabs-mode nil
              tab-width 4)
(setq use-short-answers t             ; y/n instead of yes/no
      read-answer-short t             ; other multiple-choice prompts take y/n too
      revert-buffer-quick-short-answers t ; reloading a buffer only asks y/n
      sentence-end-double-space nil   ; one space is enough after a sentence
      confirm-kill-processes nil
      ;; Undo history defaults to ~0.8MB, which a longer session exhausts.
      undo-limit (* 13 160000)
      undo-strong-limit (* 13 240000)
      undo-outer-limit (* 13 24000000)
      ;; No .#filename lock files: the configuration runs from a git repo and
      ;; should not dirty the work tree.
      create-lockfiles nil)

(global-auto-revert-mode 1)           ; reload files changed on disk
(savehist-mode 1)                     ; remember minibuffer history
(save-place-mode 1)                   ; remember the last cursor position per file
(recentf-mode 1)                      ; track recently opened files
(electric-pair-mode 1)                ; insert matching brackets automatically
(cua-mode 1)                          ; CUA keys, also enables delete-selection (typing replaces the selection)

;; The minibuffer itself: allow nested prompts (C-x C-f from inside a
;; completion) and keep the cursor out of the prompt text.
(setq enable-recursive-minibuffers t
      minibuffer-prompt-properties
      '(read-only t intangible t cursor-intangible t face minibuffer-prompt))
(add-hook 'minibuffer-setup-hook #'cursor-intangible-mode)

;;; Completion

;; Key hints: which-key is built into Emacs 30+. Holding a prefix key (C-x, C-c,
;; M-g ...) lists what can follow, which is the fastest way to learn the native
;; keybindings.
(which-key-mode 1)
(setq which-key-idle-delay 0.3)

;; Minibuffer: vertico + orderless + marginalia + consult give a vertical list,
;; fuzzy matching and a preview for M-x and C-x C-f. Only the prompt UI changes;
;; the keys stay native C-x C-f / C-x b / M-y.
(use-package vertico
  :init (vertico-mode 1))

(use-package orderless
  :init (setq completion-styles '(orderless basic)
              completion-category-defaults nil
              ;; Keep partial-completion when opening files, so paths like
              ;; /usr/sha work.
              completion-category-overrides '((file (styles partial-completion)))))

(use-package marginalia
  :init (marginalia-mode 1))

(use-package consult
  :bind (("C-x b" . consult-buffer)
         ("M-y"   . consult-yank-pop)))

;; In-buffer: corfu + cape, roughly nvim-cmp.
(use-package corfu
  :init (global-corfu-mode 1)
  :custom (corfu-auto t))               ; pop up candidates while typing

;; cape-dabbrev: only match case-sensitively when the typed word starts with a
;; capital, the same way dabbrev itself behaves.
(setq dabbrev-upcase-means-case-search t)

(defun my/cape-setup ()
  "Add cape's completion sources buffer-locally.
completion-at-point-functions is buffer-local: adding to its global value makes
the minibuffer and every other buffer try dabbrev/file completion, which only
slows completion down."
  (add-hook 'completion-at-point-functions #'cape-dabbrev nil t)
  (add-hook 'completion-at-point-functions #'cape-file nil t))

(use-package cape
  :hook ((prog-mode . my/cape-setup)
         (text-mode . my/cape-setup)))

;;; Tree-sitter

;; Emacs ships the tree-sitter core but no grammars; Fedora packages a few
;; (libtree-sitter-c.so) and Emacs finds those on its own. The rest is built from
;; source by my/treesit-install-missing-grammars below.
(require 'treesit)

(setq treesit-extra-load-path
      (list (expand-file-name "tree-sitter/" my/data-directory)))

(setq treesit-language-source-alist
      '((c   "https://github.com/tree-sitter/tree-sitter-c")
        (zig "https://github.com/tree-sitter-grammars/tree-sitter-zig")))

(defun my/treesit-install-missing-grammars ()
  "Build and install any missing grammar of `treesit-language-source-alist'.
Grammars shipped by the distribution are left alone.  Needs git and a C
compiler; inside the toolbox both are there.  The output directory is passed
explicitly: without it Emacs installs into `user-emacs-directory', which holds
configuration only."
  (interactive)
  (dolist (entry treesit-language-source-alist)
    (if (treesit-language-available-p (car entry))
        (message "tree-sitter %s: already available" (car entry))
      (message "tree-sitter %s: installing into %s"
               (car entry) (car treesit-extra-load-path))
      (treesit-install-language-grammar (car entry) (car treesit-extra-load-path)))))

;;; C and Zig major modes

;; C: use the tree-sitter mode everywhere, headers included.
(add-to-list 'major-mode-remap-alist '(c-mode . c-ts-mode))
(add-to-list 'major-mode-remap-alist '(c-or-c++-mode . c-or-c++-ts-mode))

;; Zig: Emacs 31 has no zig-ts-mode, so this is the plain MELPA `zig-mode'.
;; The grammar above is already installed for the day zig-ts-mode shows up.
(use-package zig-mode
  :mode "\\.\\(zig\\|zon\\)\\'")

;;; Flymake

;; The diagnostics front end. eglot feeds it, and so do the built-in backends
;; (Emacs Lisp byte-compilation and checkdoc). Jump between diagnostics with
;; M-g n / M-g p; list them with M-x flymake-show-buffer-diagnostics.
;;
;; Deliberately left at the quiet defaults: no text appended at the end of the
;; line (`flymake-show-diagnostics-at-end-of-line' nil) and a check half a second
;; after typing stops (`flymake-no-changes-timeout' 0.5).
(add-hook 'prog-mode-hook #'flymake-mode)

;; Emacs 30+ only runs flymake backends on content it considers trusted, and
;; `trusted-content' starts out nil: eglot then connects and answers completion
;; and xref, but never shows a single diagnostic. Trusting all of home is the
;; pragmatic choice; the trade-off is that flymake may run what a file under ~/
;; asks it to. Narrow this to specific project directories if that matters.
(setq trusted-content '("~/"))

;; The elisp byte-compile backend does not run in this Emacs: it spawns a fresh
;; `emacs -Q --batch' that compiles a copy of the buffer. That child has no
;; load-path from init.el, so it only finds what `./' and
;; `elisp-flymake-byte-compile-load-path' provide, and every (require 'my-...)
;; in init.el is reported as a missing file. Point it at lisp/ and the
;; installed packages so the checks see the same libraries the config does.
(setq elisp-flymake-byte-compile-load-path
      (append (list (expand-file-name "lisp" user-emacs-directory) "./")
              (directory-files package-user-dir t "\\`[^.]")))

;; The stock indicators are a "!" for warnings and notes and "!!" for errors,
;; which look like typos in the fringe. Use one dot per severity instead; the
;; colour comes from the flymake-*-fringe faces (red, yellow, blue).
(define-fringe-bitmap 'my/flymake-dot [0 24 60 60 60 24 0] nil nil 'center)
(setq flymake-error-bitmap   '(my/flymake-dot flymake-error-fringe)
      flymake-warning-bitmap '(my/flymake-dot flymake-warning-fringe)
      flymake-note-bitmap    '(my/flymake-dot flymake-note-fringe))

;;; Eglot

;; eglot already maps clangd to c-mode/c-ts-mode and zls to zig-mode/zig-ts-mode;
;; all that is missing is starting it automatically.
(use-package eglot
  :ensure nil                          ; built in
  :hook ((c-ts-mode . eglot-ensure)
         (c-or-c++-ts-mode . eglot-ensure)
         (zig-mode . eglot-ensure))
  :custom
  (eglot-autoshutdown t)               ; stop the server when its last buffer closes
  (eglot-report-progress nil))         ; no progress spam in the echo area

;;; Ghostel(better terminal)

(use-package ghostel
  :ensure t)

(require 'ghostel-compile)

(global-set-key (kbd "C-c c") #'ghostel-compile)

;;; Built-in tooling

(setq ansi-color-for-comint-mode t    ; color ANSI output from shells and compilation
      compilation-ask-about-save nil  ; M-x compile does not ask to save first
      dired-free-space nil            ; no free-space line in the dired header
      ediff-window-setup-function #'ediff-setup-windows-plain
      diff-font-lock-prettify t)      ; collapse hunk headers onto one line

(add-hook 'compilation-filter-hook #'ansi-color-compilation-filter)

;; These commands ask for confirmation once; undo that.
(dolist (cmd '(narrow-to-region narrow-to-page upcase-region downcase-region
               erase-buffer scroll-left set-goal-column))
  (put cmd 'disabled nil))
(with-eval-after-load 'dired
  (put 'dired-find-alternate-file 'disabled nil))

(provide 'my-prog)
;;; my-prog.el ends here
