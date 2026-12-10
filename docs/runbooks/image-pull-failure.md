# Image pull failure (ErrImagePull / ImagePullBackOff)

**Signal:** alert `PodsUnavailable`; new pods stuck in `waiting=ErrImagePull` or `ImagePullBackOff`; Deployment shows unavailable replicas; PlatformService `Ready=False` after an image change.

**Meaning:** the kubelet can't download the image: wrong tag, wrong registry, missing credentials, or (on kind) an image never loaded with `kind load docker-image`.

## Check
1. `get_service_status`: the `image=` value and which pods are waiting, with the message.
2. `get_pod_events`: `Failed` events with text like `not found`, `manifest unknown`, `unauthorized` or `pull access denied`.
3. Old pods keep serving during a rolling update (maxUnavailable 25%), so users may see no errors yet.

## Fix
Set `spec.image` on the PlatformService back to a tag that exists (`kubectl edit ps <service>`). The operator owns the Deployment image, so editing the Deployment directly is reverted.

## Recovery check
`get_service_status` shows all pods Ready and `updated` equals `replicas`.
