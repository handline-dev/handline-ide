// The sentences the agreed join and leave screens say: what to do on the Mac, which no label here can show.
const WHERE = 'Settings › Devices › Connect a device.';
export const OPEN_ON_MAC = `In Handline on your Mac, open\n${WHERE}`; // copy-ok: the agreed words
export const COPY_ON_MAC = `Copy the link in Handline on your Mac:\n${WHERE}`; // copy-ok: the agreed words
export const CODE_GONE = 'This code no longer works. Make a new one on your Mac.'; // copy-ok: the agreed words
export const MAC_OFFLINE = 'Handline is not running on your Mac. Open it there, then try again.'; // copy-ok: the agreed words
export const CAMERA_OFF = 'To scan the code, turn on Camera for Handline in Settings.'; // copy-ok: the agreed words
export const LEAVING = 'This phone stops getting its requests and chats. You can join again with a new code.'; // copy-ok: the agreed words
export const declineLater = (from: string) => `To join later, you'll need a new invite from ${from}.`; // copy-ok: the agreed words
export const INVITE_GONE = (from: string) => `It was used or has expired. Ask ${from} for a new one.`; // copy-ok: the agreed words
export const inCluster = (cluster: string) => `This account is in ${cluster} already. To add this phone, scan the code on your Mac.`; // copy-ok: the agreed words
export const offlineUntil = (cluster: string) => `${cluster} can't be joined until it's back online.`; // copy-ok: the agreed words
