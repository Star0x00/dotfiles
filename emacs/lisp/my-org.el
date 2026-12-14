;;; my-org.el --- Org: outline, capture and agenda -*- lexical-binding: t; -*-

;;; Commentary:
;; Org is the place for todos, dates and, from now on, notes. Only the built-in
;; parts are turned on: no org-modern, no org-roam, nothing from ELPA. The
;; workflow is deliberately small:
;;
;;   C-c n    capture a thought into inbox.org (a todo or a note)
;;   C-c C-w  refile the entry to gtd.org or notes.org
;;   C-c a a  look at the current week
;;
;; Files live in ~/Documents/org, outside this repository; they can be tracked
;; with git the same way the Obsidian vault is. Capture is not on Org's default
;; C-c c because my-prog.el already binds that to ghostel-compile.

;;; Code:

;; Declarations so byte-compiling this file (flymake does that on the fly) does
;; not warn about options that only exist once Org is loaded.
(defvar org-agenda-files)
(defvar org-capture-templates)
(defvar org-default-notes-file)
(defvar org-directory)
(defvar org-log-done)
(defvar org-refile-targets)

(defvar my/org-directory (expand-file-name "~/Documents/org/")
  "Directory holding the Org files.")

;; Capture creates its target file on first use, but an agenda with no files at
;; all is more confusing than an empty one.
(make-directory my/org-directory t)

;; Everything is set in :init and the keys are autoloaded, so Org itself is only
;; loaded on the first C-c a / C-c n / C-c l. :ensure nil keeps an ELPA copy from
;; shadowing the Org that ships with Emacs.
(use-package org
  :ensure nil
  :init
  (setq org-directory my/org-directory
        org-agenda-files (list my/org-directory)
        org-default-notes-file (expand-file-name "inbox.org" my/org-directory)
        org-log-done 'time       ; note when a TODO was finished
        org-refile-targets '((org-agenda-files :maxlevel . 3))
        org-capture-templates
        '(("t" "TODO" entry (file "inbox.org")
           "* TODO %?\n%U")
          ("n" "Note" entry (file "inbox.org")
           "* %?\n%U")))
  :bind (("C-c a" . org-agenda)
         ("C-c n" . org-capture)
         ("C-c l" . org-store-link)))

(provide 'my-org)
;;; my-org.el ends here
