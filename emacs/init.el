;;; init.el --- A minimal configuration built from scratch -*- lexical-binding: t; -*-

;;; Commentary:
;; Goal: a lean vanilla Emacs with its own keybindings, learned on demand through
;; which-key. The configuration is split into modules under lisp/, loaded in this
;; order:
;;   my-packages  XDG directories, package.el, use-package
;;   my-ui        theme, fonts, line numbers, scrolling
;;   my-prog      editing behavior, completion, tree-sitter, flymake, eglot
;;   my-org       Org: capture, agenda, refile targets
;;
;; To add a feature, append a (use-package ...) block to the module it belongs
;; to. A new area gets a new file under lisp/, added to the requires below.

;;; Code:

(add-to-list 'load-path (expand-file-name "lisp" user-emacs-directory))

(require 'my-packages)
(require 'my-ui)
(require 'my-prog)
(require 'my-org)

(provide 'init)
;;; init.el ends here
