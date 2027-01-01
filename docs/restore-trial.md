# Trying the restore wizard in Windows Sandbox

The tests of the restore wizard use fakes: they never touch a real registry, winget or git. Before a release that changes the
wizard, run it once on a clean Windows. Windows Sandbox is a throwaway Windows 11 that needs no setup and is deleted when it closes.
This is done by hand; it is not automated.

## Before you start

- Windows 11 Pro or Enterprise with the *Windows Sandbox* feature on (WinForge can turn it on; it needs a restart).
- A full copy of a PC (`winforge-backup.zip`), made with "Everything on this PC". Use a copy made for the trial: the sandbox
  can read everything the zip holds.
- The WinForge installer (`WinForge-<tag>-setup.exe`) of the build you are trying.

## Configuration

Save this as `restore-trial.wsb`, with your own folders in the two `HostFolder` lines, and double-click it. Both folders are
mapped **read-only**, so the sandbox cannot change them.

```xml
<Configuration>
  <Networking>Enable</Networking>
  <MappedFolders>
    <MappedFolder>
      <HostFolder>C:\path\to\folder\with\the\zip</HostFolder>
      <SandboxFolder>C:\Users\WDAGUtilityAccount\Desktop\copy</SandboxFolder>
      <ReadOnly>true</ReadOnly>
    </MappedFolder>
    <MappedFolder>
      <HostFolder>C:\path\to\folder\with\the\installer</HostFolder>
      <SandboxFolder>C:\Users\WDAGUtilityAccount\Desktop\installer</SandboxFolder>
      <ReadOnly>true</ReadOnly>
    </MappedFolder>
  </MappedFolders>
</Configuration>
```

## Steps

1. Install WinForge from the `installer` folder and open it. Go to *Settings backup* > *Rebuild from a backup* > *Choose a copy…*
   and pick the zip from `copy`.
2. Check that the copy shows as checked, and that the eleven steps appear with their counts.
3. Go through the steps in order. For each, read what is offered, apply the ticked entries and check the result on the PC
   (apps present, files in place, variables in *Environment variables*, features in *Windows Features*, repositories cloned).
4. In step 3, open a recipe's script, approve one and confirm that it appears in `%APPDATA%\WinForge\recipes` and that
   `approved.json` lists its hash.
5. Close WinForge in the middle of step 2 or 8, open it again, pick the same copy and check that finished items show as done and
   none runs twice.
6. In step 10, check the list of secrets, sign-ins and anything that failed.

## What the sandbox cannot show

Report these as **untried**, not as passing:

- Drivers and anything that needs real hardware.
- Windows features that need a restart to take effect (the sandbox can be restarted, but the trial ends with it).
- Microsoft Store apps and packages from the `msstore` source.
- Sign-ins: browsers, SSH keys, Git hosts, cloud CLIs, game stores.
- Large Ollama models and games, which are too big for the sandbox's disk and time.
- Anything that depends on this PC's own accounts or network shares.

## Reporting

Write down the WinForge version, the date, which steps you tried and what went wrong. Do not paste the copy, its checksums or
any path of your PC into a public issue.
