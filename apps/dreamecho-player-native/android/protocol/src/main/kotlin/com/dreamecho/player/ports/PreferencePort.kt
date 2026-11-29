package com.dreamecho.player.ports

import com.dreamecho.player.domain.*

interface PreferencePort : AutoCloseable {
    fun current(authorization: String): CurrentPreference

    fun prepare(
        owner: Owner,
        current: CurrentPreference,
        text: String,
        correction: Boolean,
        key: String,
    ): OriginalPreference

    fun prepareForget(owner: Owner, current: CurrentPreference, key: String): OriginalPreference

    fun submit(original: OriginalPreference, authorization: String): PreferenceCommandReceipt

    fun recover(original: OriginalPreference, authorization: String): PreferenceCommandReceipt?

    fun source(address: AddressPreference, authorization: String): AddressSource?
}
