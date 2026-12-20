# Privacy

Effective December 19, 2026

Handline runs on your own computers. Your tasks, chats, files, code and agents stay there. Our server keeps only what it
needs to sign you in, connect your devices and keep the service safe.

Handline is made by PIOTEE LLC, 440 N Barranca Ave #3696, Covina, CA 91723, USA ("we"). For anything about your data, write
to [support@handline.dev](mailto:support@handline.dev).

## What our server keeps

You can use Handline on one computer without an account. Our server keeps the following once you sign in, and for each device or person that joins
a cluster whose owner has signed in. (A cluster is the computers, phones and people that work together in one Handline.)

| What                                                                                                                                                                       | Why                                                                              | How long                                                                                                                            |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| Your email address, and your account's id number at Google or GitHub                                                                                                       | To know it is you when you sign in                                               | Until your account is deleted                                                                                                       |
| Your cluster: an id, and which account owns it                                                                                                                             | To connect your devices                                                          | Until your account is deleted                                                                                                       |
| Each device: an id, computer or phone, whether it is an owner's machine, when it was added and last seen, its public encryption key, and a one-way hash of its sign-in key | To let your devices, and only yours, find each other                             | Until the device is removed                                                                                                         |
| Membership: which account joined which cluster, when, and a short code the cluster uses for that person                                                                    | To let an invited person in                                                      | Until the owner removes the person, or the person deletes their account                                                             |
| Invites and join links: a one-way hash, the cluster, for an invite the person's code, and when it ends                                                                     | To accept a link once                                                            | An unused one ends after 7 days (an invite) or 15 minutes (a join link). Its record may stay on our server after it is used or ends |
| How many bytes passed through our relay per day, for the account that owns the cluster                                                                                     | To keep the relay within its limits                                              | Until your account is deleted                                                                                                       |
| A sign-in in progress. For a sign-in with a code, also the country it was asked from, as our host Cloudflare reports it                                                    | To finish it, and to show the person who approves it where the request came from | A sign-in not finished stops working after 15 minutes. Its record may stay on our server                                            |
| Each device's use per day: how many times it connected to our server, how long it stayed connected, how many bytes our relay passed for it, and the country the connection came from, as Cloudflare reports it. Never what was sent | To run the service, keep it secure and prevent abuse; use is also counted, only as totals | 12 months, then our server deletes it |
| The IP address a device connects to our relay from, and the one you sign in from | To keep the service secure and prevent abuse | 30 days, then our server deletes it |

When you sign in, Google or GitHub also sends us your name, your picture and an access token. We do not keep them.
We never see your password.

While you sign in, our server sets cookies that the sign-in needs. We use no other cookies.

## What our server does not keep

- Your tasks, chats, files, code, or anything your agents write
- The names of people, devices or clusters. An invite link carries the inviter's name and the cluster's name after the `#`, and a browser does not send that part to us
- Your Claude, ChatGPT or other AI account, or its keys
- Your browser version, or an IP address beyond the 30 days above. Our host, Cloudflare, also handles IP addresses to deliver the traffic (see [Services your app talks to](#services-your-app-talks-to))

Handline has no analytics, no advertising and no crash reporting that sends data to us. We do not sell personal data or
share it for advertising. Nobody collects your activity across other sites through Handline, so a browser's
"Do Not Track" signal changes nothing here.

## The relay

When two of your devices cannot reach each other directly, their traffic passes through our relay. It is encrypted between
your devices, and the relay cannot read it. The relay sees which devices of the cluster are connected and how many bytes pass.
It counts the bytes and does not keep the traffic. Its records are about connections, never their content.

## People in the same cluster

If you join someone's cluster, their computers keep the work you do there: your tasks, comments, chats, the name you give,
and a short handle made from your name or the first part of your email. The cluster's owner controls that data, not us. Ask them
to change or delete it. Other members can see your name and your work.

If you invite people, you control the data your cluster keeps about them.

## Services your app talks to

| Service          | When                                                                                                                                       | What it gets                                                    |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------- |
| Cloudflare       | It hosts this site, our server and the relay                                                                                               | Your IP address and the request; our database is stored there   |
| Google or GitHub | You choose to sign in with one                                                                                                             | That you are signing in to Handline                             |
| GitHub           | This site shows the newest version; the installed app looks for an update a minute after it opens and every half hour                      | Your IP address and an ordinary web request                     |
| Google           | You or an agent search from the app's web tab, or an agent's browser is downloaded for the first time (its version list comes from GitHub) | Your search words, or the download request; and your IP address |

Your agents run on tools you install and sign in to yourself, such as Claude Code or Codex. What you give an agent goes to that
tool's maker under your own agreement with them, and Handline asks those tools how much of your plan is used. The tools, the
websites you or your agents open, and git hosts such as GitHub have their own privacy policies.

## Deleting and getting your data

- To delete your account, write to [support@handline.dev](mailto:support@handline.dev) from the email address you sign in with. We delete it by hand
  within 30 days. This works whether you own a cluster or joined one.
- If you own the cluster, you can remove your other devices in the app, and they are removed from our server.
- If you joined someone's cluster, choose Leave in the app. The owner's computer then removes your device from our server, once it is online.
  Your membership stays until the owner removes you or you delete your account; then it and your devices there are deleted from our server.
- For anything else, such as removing a computer of yours, getting a copy of what we keep about you, or correcting it, write to
  [support@handline.dev](mailto:support@handline.dev). We answer within 30 days.
- Deleted data can stay in our host's automatic database backups for up to 7 days.
- What is on your own computers is yours to delete. We cannot reach it.

You can use these rights wherever you live. The law where you live may give you more, such as the right to object to or limit our
use of your data, or to take it elsewhere; write to us and we will honour it. We will not treat you worse for using a right.

## Why we may use your data

We use the data above to provide the service you asked for (our contract with you), and to keep it secure, within its
limits and free of abuse (our legitimate interest). We may suspend an account that abuses the service. We make no automated decisions about you that have legal effects. Without an email we cannot sign you in, but
Handline still works on one computer.

We are in the United States, and our host runs in many countries, so your data may be handled outside yours.

We do not sell or share these records. We may disclose data if the law requires it, and answer such a request only from what we
still hold. If the company or the service passes to someone else, the data above passes with it,
and this page still applies to it until a new one is posted as below.

## Children

Handline is not for children under 13, and we do not knowingly keep their data. If you think we do, write to us and we will delete it.

## Changes

When this page changes in a way that matters to you, we will post the new text here with its date, and say so in the app's release notes,
before the change takes effect.
