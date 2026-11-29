package com.dreamecho.player.ports

import com.dreamecho.player.domain.*

interface OperationPort {
    fun createTurn(request: OriginalTurn, authorization: String): AcceptedTurn

    fun recover(request: RecoveryQuery, authorization: String): Recovery
}
