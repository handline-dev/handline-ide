// What the OS would run, install or script when it opens a file, by the file's extension. Plain, with no node import, so the preload answers the page from the same list.

/** Revealed or refused, never opened. A minimum, not a complete list. */
const RUNS = new Set(
  (
    'app command tool terminal workflow action scpt scptd applescript osax sh bash zsh fish csh tcsh ksh pl rb py pyw pyc tcl js mjs jse class jar jnlp exe bat cmd com scr ps1 vbs vbe wsf wsh hta cpl msc run appimage desktop ' +
    'pkg mpkg ipa dmg iso img cdr dvdr udif toast sparseimage sparsebundle msi msp msix appx appinstaller deb rpm flatpakref snap reg pif mobileconfig configprofile provisionprofile crx safariextz settingcontent-ms appref-ms ' +
    'lnk url webloc inetloc fileloc vncloc afploc smbloc ftploc nfsloc scf shortcut code-workspace ' +
    'html htm shtml shtm xhtml xht mht mhtml webarchive svg ' +
    'prefpane saver qlgenerator plugin bundle'
  ).split(' '),
);

/** Whether a file of this name or path is one of those, by what follows its last dot. */
export const runs = (name: string): boolean =>
  RUNS.has(
    name
      .slice(name.lastIndexOf('.') + 1)
      .trim()
      .toLowerCase(),
  ) && name.includes('.');
